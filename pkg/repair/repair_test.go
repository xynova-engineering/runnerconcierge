package repair

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/behaviorengineering/gitvalet/pkg/gitexec"
	"github.com/behaviorengineering/runnerconcierge/pkg/service"
)

type seqExec struct {
	gitexec.Exec
	calls []string
}

func (s *seqExec) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	s.calls = append(s.calls, name+":"+join(args))
	if name == "whoami" {
		return []byte("testuser\n"), nil
	}
	return []byte("ok"), nil
}

func (s *seqExec) LookPath(name string) (string, error) {
	if name == "gitlab-runner" {
		return "/usr/local/bin/gitlab-runner", nil
	}
	return "", nil
}

func join(args []string) string {
	out := ""
	for i, a := range args {
		if i > 0 {
			out += " "
		}
		out += a
	}
	return out
}

func TestRepairRequiresConfig(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := Run(ctx, Options{Exec: &seqExec{}, AllowDestructive: true})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestMergeConfigSamePathDoesNotDuplicate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	want := []byte("[[runners]]\nname = \"runner\"\n")
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := mergeConfig(path, path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("same-path merge changed config: got %q, want %q", got, want)
	}
}

func TestHasTargetService(t *testing.T) {
	services := []service.Ownership{{ServiceName: "gitlab-runner"}}
	if hasTargetService(nil, "gitlab-runner") {
		t.Fatal("reported a target service in an empty service list")
	}
	if hasTargetService(services, "") {
		t.Fatal("reported a target service for an empty target name")
	}
	if !hasTargetService(services, "GITLAB-RUNNER") {
		t.Fatal("did not match the discovered target service")
	}
}

func TestHasRunningServiceForConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.toml")
	services := []service.Ownership{{
		ServiceName: "gitlab-runner",
		ConfigPath:  configPath,
		Role:        service.RoleSupervisor,
		ProcessUp:   true,
	}}
	if !hasRunningServiceForConfig(services, "gitlab-runner", configPath) {
		t.Fatal("expected matching running service")
	}
	if hasRunningServiceForConfig(services, "gitlab-runner", configPath+".other") {
		t.Fatal("accepted service with a different config path")
	}
	services[0].Role = service.RoleFixture
	if !hasRunningServiceForConfig(services, "gitlab-runner", configPath) {
		t.Fatal("rejected the live test's own running service")
	}
	services[0].Role = service.RoleHelper
	if hasRunningServiceForConfig(services, "gitlab-runner", configPath) {
		t.Fatal("accepted a helper that does not run gitlab-runner")
	}
	services[0].Role = service.RoleSupervisor
	services[0].ProcessUp = false
	if hasRunningServiceForConfig(services, "gitlab-runner", configPath) {
		t.Fatal("accepted a stopped service")
	}
}

// slowManager reports its service as running only from the given ListOwnership call on.
type slowManager struct {
	service.Manager
	item  service.Ownership
	upAt  int
	calls int
}

func (m *slowManager) ListOwnership(context.Context) ([]service.Ownership, error) {
	m.calls++
	item := m.item
	item.ProcessUp = m.upAt > 0 && m.calls >= m.upAt
	return []service.Ownership{item}, nil
}

func TestWaitForService(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.toml")
	item := service.Ownership{ServiceName: "gitlab-runner", ConfigPath: configPath, Role: service.RoleSupervisor}

	slow := &slowManager{item: item, upAt: 3}
	waitForService(context.Background(), slow, "gitlab-runner", configPath, time.Minute, time.Millisecond)
	if slow.calls != 3 {
		t.Fatalf("stopped after %d checks, want 3", slow.calls)
	}

	never := &slowManager{item: item}
	waitForService(context.Background(), never, "gitlab-runner", configPath, 20*time.Millisecond, time.Millisecond)
	if never.calls == 0 {
		t.Fatal("never checked the service")
	}
}

func TestResolveTargetHomebrew(t *testing.T) {
	const userConfig, otherConfig = "/u/.gitlab-runner/config.toml", "/u/other.toml"
	unit := service.Ownership{ServiceName: "sh.brew.gitlab-runner", Kind: "launchd", ConfigPath: userConfig}
	formula := service.Ownership{ServiceName: "gitlab-runner", Kind: "brew_services", State: "started", ConfigPath: userConfig}
	idle := formula
	idle.State = "none"
	own := service.Ownership{ServiceName: "my-gitlab-runner", Kind: "launchd", ConfigPath: otherConfig}

	tests := []struct {
		name     string
		opts     Options
		services []service.Ownership
		want     string
		wantBrew bool
	}{
		{"found by config", Options{ConfigPath: userConfig}, []service.Ownership{unit, formula}, "sh.brew.gitlab-runner", true},
		{"unit by name", Options{ServiceName: "sh.brew.gitlab-runner"}, []service.Ownership{unit, formula}, "sh.brew.gitlab-runner", true},
		{"formula by name", Options{ServiceName: "gitlab-runner"}, []service.Ownership{unit, formula}, "gitlab-runner", true},
		{"idle formula shares the default name", Options{ServiceName: "gitlab-runner"}, []service.Ownership{idle}, "gitlab-runner", false},
		{"own service beside Homebrew", Options{ConfigPath: otherConfig}, []service.Ownership{unit, formula, own}, "my-gitlab-runner", false},
		{"new named service", Options{ServiceName: "new"}, []service.Ownership{unit, formula}, "new", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, brew := resolveTarget(tt.opts, tt.services)
			if got != tt.want || brew != tt.wantBrew {
				t.Fatalf("got %q brew=%v, want %q brew=%v", got, brew, tt.want, tt.wantBrew)
			}
		})
	}
}

func TestCheckHomebrewConfig(t *testing.T) {
	userConfig, _, _ := service.DefaultPaths()
	if err := checkHomebrewConfig(Options{ConfigPath: userConfig}); err != nil {
		t.Fatalf("refused the config Homebrew uses: %v", err)
	}
	if err := checkHomebrewConfig(Options{ConfigPath: filepath.Join(t.TempDir(), "config.toml")}); err == nil {
		t.Fatal("accepted a config Homebrew never reads")
	}
}

func TestIsHomebrewTarget(t *testing.T) {
	services := []service.Ownership{
		{ServiceName: "my-gitlab-runner", Kind: "launchd"},
		{ServiceName: "gitlab-runner", Kind: "brew_services"},
	}
	// Moving my-gitlab-runner to Homebrew must uninstall its own unit, not Homebrew's.
	if isHomebrewTarget(services, "my-gitlab-runner") || isHomebrewTarget(services, "missing") {
		t.Fatal("took another service for Homebrew's")
	}
	if !isHomebrewTarget(services, "gitlab-runner") {
		t.Fatal("did not recognise Homebrew's service")
	}
}
