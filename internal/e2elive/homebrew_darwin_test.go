//go:build e2e_live && darwin

package e2elive

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/behaviorengineering/gitvalet/pkg/gitexec"
	"github.com/behaviorengineering/runnerconcierge/internal/e2elive/fixture"
	"github.com/behaviorengineering/runnerconcierge/pkg/install"
	"github.com/behaviorengineering/runnerconcierge/pkg/repair"
	"github.com/behaviorengineering/runnerconcierge/pkg/service"
)

// TestHomebrewRepair repairs a runner that Homebrew manages. Homebrew's service always
// uses the user's own config, so this only runs on a machine without a runner.
func TestHomebrewRepair(t *testing.T) {
	if os.Getenv("E2E_LIVE_MODE") != "fixture" {
		skipOrFatal(t, "E2E_LIVE_MODE=fixture required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	exec := gitexec.New()
	mgr := service.New(exec)

	configPath, _, _ := service.DefaultPaths()
	dir := filepath.Dir(configPath)
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		skipOrFatal(t, dir+" exists: this machine may have a real runner")
	}
	list, err := mgr.ListOwnership(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range list {
		if o.Registered() {
			skipOrFatal(t, "a runner service exists: "+o.ServiceName)
		}
	}
	if _, err := install.New(exec).Ensure(ctx, install.ToolGitLabRunner, true); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer stopCancel()
		if err := mgr.Uninstall(stopCtx, service.UninstallOpts{UseBrew: true}); err != nil {
			t.Errorf("stop the Homebrew service: %v", err)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	if _, err := fixture.WriteSyntheticTOML(dir, "homebrew"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Install(ctx, service.InstallOpts{UseBrewServices: true}); err != nil {
		t.Fatal(err)
	}

	res, err := repair.Run(ctx, repair.Options{Exec: exec, ConfigPath: configPath, AllowDestructive: true})
	if err != nil {
		if res != nil && res.After != nil {
			t.Logf("services after repair: %+v", res.After.Services)
		}
		t.Fatal(err)
	}
	running := false
	for _, o := range res.After.Services {
		t.Logf("%s kind=%s state=%s up=%v config=%s command=%q", o.ServiceName, o.Kind, o.State, o.ProcessUp, o.ConfigPath, o.Command)
		if o.Kind == "launchd" && o.IsHomebrew() {
			running = o.ProcessUp
			// gitlab-runner install would have written --config into Homebrew's unit.
			if strings.Contains(o.Command, "--config") {
				t.Errorf("repair replaced Homebrew's unit: %s", o.Command)
			}
		}
	}
	if !running {
		t.Error("Homebrew's service is not running after repair")
	}
}
