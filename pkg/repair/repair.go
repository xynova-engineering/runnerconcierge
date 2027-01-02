package repair

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/behaviorengineering/gitvalet/pkg/gitexec"
	"github.com/behaviorengineering/runnerconcierge/pkg/errdefs"
	"github.com/behaviorengineering/runnerconcierge/pkg/inventory"
	"github.com/behaviorengineering/runnerconcierge/pkg/prompt"
	"github.com/behaviorengineering/runnerconcierge/pkg/service"
)

const (
	serviceUpTimeout  = 20 * time.Second
	serviceUpInterval = 500 * time.Millisecond
)

// Options controls repair execution.
type Options struct {
	Exec             gitexec.Exec
	Prompter         prompt.Prompter
	ConfigPath       string
	ServiceName      string
	WindowsPassword  string
	AllowDestructive bool
	LoginUser        string
	MoveConfigToUser bool
	UseBrewServices  bool
}

// Result holds before/after inventory and backup path.
type Result struct {
	Before     *inventory.Report
	After      *inventory.Report
	BackupPath string
}

// Run uninstalls a bad service unit and reinstalls under the login user.
func Run(ctx context.Context, opts Options) (*Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errdefs.New("repair.Run", errdefs.CodeMissingDeadline, "context missing deadline", nil)
	}
	if opts.Exec == nil {
		return nil, fmt.Errorf("repair: exec is nil")
	}
	if strings.TrimSpace(opts.ConfigPath) == "" {
		return nil, fmt.Errorf("repair: config path is required")
	}
	login := strings.TrimSpace(opts.LoginUser)
	if login == "" {
		u, err := service.LoginUser(opts.Exec)
		if err != nil {
			return nil, err
		}
		login = u
	}
	if !opts.AllowDestructive {
		if opts.Prompter == nil {
			return nil, fmt.Errorf("repair: pass --yes or run interactively")
		}
		msg := fmt.Sprintf("Rebind runner service for config %q as login user %q? This affects ALL [[runners]] in that config.", opts.ConfigPath, login)
		ok, err := opts.Prompter.Confirm(ctx, msg)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("repair: cancelled")
		}
	}
	before, err := inventory.Run(ctx, inventory.Options{Exec: opts.Exec, LoginUser: login, ExtraConfigPaths: []string{opts.ConfigPath}})
	if err != nil {
		return nil, err
	}
	svcMgr := service.New(opts.Exec)
	services, err := svcMgr.ListOwnership(ctx)
	if err != nil && !isUnsupported(err) {
		return nil, err
	}
	targetName, useBrew := resolveTarget(opts, services)
	if len(services) > 1 && strings.TrimSpace(opts.ServiceName) == "" && targetName == "" {
		return nil, fmt.Errorf("repair: multiple gitlab-runner services found; pass --service NAME")
	}
	if needsElevation(before, opts.ConfigPath) && !inventoryHasElevated(before) {
		return nil, errdefs.New("repair.Run", errdefs.CodeElevationRequired, "elevation required to repair this service", nil)
	}
	if useBrew {
		if err := checkHomebrewConfig(opts); err != nil {
			return nil, err
		}
	}
	backup, err := snapshotConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}
	cfgPath := opts.ConfigPath
	workDir := filepath.Dir(cfgPath)
	if opts.MoveConfigToUser && service.IsSystemConfigPath(cfgPath) {
		userCfg, userWork, _ := service.DefaultPaths()
		if userCfg != "" {
			if err := mergeConfig(cfgPath, userCfg); err != nil {
				return nil, err
			}
			cfgPath = userCfg
			workDir = userWork
		}
	}
	bin, err := opts.Exec.LookPath("gitlab-runner")
	if err != nil {
		return nil, errdefs.New("repair.Run", errdefs.CodeRunnerBinaryMissing, "gitlab-runner not on PATH", err)
	}
	un := service.UninstallOpts{
		BinaryPath:  bin,
		ConfigPath:  cfgPath,
		ServiceName: targetName,
		UseBrew:     isHomebrewTarget(services, targetName),
	}
	if hasTargetService(services, targetName) {
		if err := svcMgr.Uninstall(ctx, un); err != nil {
			return nil, err
		}
	}
	if useBrew && !un.UseBrew {
		// The runner moves to Homebrew's service, which has its own name.
		targetName = service.HomebrewServiceName
	}
	winUser := login
	if runtime.GOOS == "windows" {
		if strings.TrimSpace(opts.WindowsPassword) == "" {
			return nil, errdefs.New("repair.Run", errdefs.CodeServiceLogon, "Windows password required for service install", nil)
		}
		winUser = os.Getenv("USERNAME")
		if winUser == "" {
			winUser = login
		}
	}
	if err := svcMgr.Install(ctx, service.InstallOpts{
		BinaryPath:       bin,
		ConfigPath:       cfgPath,
		WorkingDirectory: workDir,
		ServiceName:      targetName,
		WindowsUser:      winUser,
		WindowsPassword:  opts.WindowsPassword,
		UseBrewServices:  useBrew,
	}); err != nil {
		return nil, fmt.Errorf("repair: install failed (backup at %s): %w", backup, err)
	}
	if err := svcMgr.Start(ctx, service.StartOpts{ServiceName: targetName, UseBrew: useBrew}); err != nil {
		return nil, fmt.Errorf("repair: start failed (backup at %s): %w", backup, err)
	}
	waitForService(ctx, svcMgr, targetName, cfgPath, serviceUpTimeout, serviceUpInterval)
	after, err := inventory.Run(ctx, inventory.Options{Exec: opts.Exec, LoginUser: login, ExtraConfigPaths: []string{cfgPath}})
	if err != nil {
		return nil, err
	}
	if !hasRunningServiceForConfig(after.Services, targetName, cfgPath) {
		return &Result{Before: before, After: after, BackupPath: backup}, fmt.Errorf("repair: replacement service was not verified; system config kept at %s (backup at %s)", opts.ConfigPath, backup)
	}
	if inventory.HasBlockingForTarget(after, cfgPath, targetName) {
		return &Result{Before: before, After: after, BackupPath: backup}, fmt.Errorf("repair: blocking findings remain after repair")
	}
	if opts.MoveConfigToUser && service.IsSystemConfigPath(opts.ConfigPath) {
		same, err := samePath(opts.ConfigPath, cfgPath)
		if err != nil {
			return &Result{Before: before, After: after, BackupPath: backup}, err
		}
		if !same {
			if err := os.Remove(opts.ConfigPath); err != nil {
				return &Result{Before: before, After: after, BackupPath: backup}, fmt.Errorf("repair: could not retire system config %s (backup at %s): %w", opts.ConfigPath, backup, err)
			}
			after, err = inventory.Run(ctx, inventory.Options{Exec: opts.Exec, LoginUser: login, ExtraConfigPaths: []string{cfgPath}})
			if err != nil {
				return &Result{Before: before, After: after, BackupPath: backup}, err
			}
			if inventory.HasBlockingForTarget(after, cfgPath, targetName) {
				return &Result{Before: before, After: after, BackupPath: backup}, fmt.Errorf("repair: blocking findings remain after retiring system config")
			}
		}
	}
	return &Result{Before: before, After: after, BackupPath: backup}, nil
}

func snapshotConfig(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	backup := path + ".repair-bak-" + time.Now().UTC().Format("20060102T150405Z")
	if err := os.WriteFile(backup, data, 0o600); err != nil {
		return "", err
	}
	return backup, nil
}

func mergeConfig(from, to string) error {
	same, err := samePath(from, to)
	if err != nil {
		return err
	}
	if same {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if _, err := os.Stat(to); err == nil {
		existing, err := os.ReadFile(to)
		if err != nil {
			return err
		}
		merged := make([]byte, 0, len(existing)+1+len(data))
		merged = append(merged, existing...)
		merged = append(merged, '\n')
		merged = append(merged, data...)
		data = merged
	}
	return os.WriteFile(to, data, 0o600)
}

func samePath(first, second string) (bool, error) {
	first, err := filepath.Abs(first)
	if err != nil {
		return false, err
	}
	second, err = filepath.Abs(second)
	if err != nil {
		return false, err
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(first, second), nil
	}
	return first == second, nil
}

func hasTargetService(services []service.Ownership, targetName string) bool {
	if strings.TrimSpace(targetName) == "" {
		return false
	}
	for _, item := range services {
		if strings.EqualFold(item.ServiceName, targetName) {
			return true
		}
	}
	return false
}

// isHomebrewTarget reports whether the named service is the one Homebrew manages now.
func isHomebrewTarget(services []service.Ownership, targetName string) bool {
	for _, item := range services {
		if strings.EqualFold(item.ServiceName, targetName) {
			return item.IsHomebrew()
		}
	}
	return false
}

// waitForService gives a started service time to come up: start returns before
// the service reports that it runs. The caller's inventory decides the outcome.
func waitForService(ctx context.Context, mgr service.Manager, targetName, configPath string, timeout, interval time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		services, err := mgr.ListOwnership(ctx)
		if err == nil && hasRunningServiceForConfig(services, targetName, configPath) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// runsRunner reports whether a unit with this role runs gitlab-runner itself.
// The live test's own service has the fixture role and runs the same command.
func runsRunner(role string) bool {
	return role == service.RoleSupervisor || role == service.RoleFixture
}

func hasRunningServiceForConfig(services []service.Ownership, targetName, configPath string) bool {
	for _, item := range services {
		if targetName != "" && !strings.EqualFold(item.ServiceName, targetName) {
			continue
		}
		if !runsRunner(item.Role) || !item.ProcessUp {
			continue
		}
		same, err := samePath(item.ConfigPath, configPath)
		if err == nil && same {
			return true
		}
	}
	return false
}

// resolveTarget names the service to repair and reports whether Homebrew manages it.
func resolveTarget(opts Options, services []service.Ownership) (string, bool) {
	if name := strings.TrimSpace(opts.ServiceName); name != "" {
		for _, s := range services {
			if strings.EqualFold(s.ServiceName, name) {
				// Homebrew's idle entry has the same name as gitlab-runner's own default service.
				return name, opts.UseBrewServices || (s.IsHomebrew() && s.Registered())
			}
		}
		return name, opts.UseBrewServices
	}
	for _, s := range services {
		if s.ConfigPath == opts.ConfigPath || strings.TrimSpace(s.ConfigPath) == "" {
			return s.ServiceName, opts.UseBrewServices || s.IsHomebrew()
		}
	}
	if len(services) == 1 {
		return services[0].ServiceName, opts.UseBrewServices || services[0].IsHomebrew()
	}
	return "", opts.UseBrewServices
}

// checkHomebrewConfig refuses a config that Homebrew's service would never read: its
// command has no --config, so it always runs the login user's own config.
func checkHomebrewConfig(opts Options) error {
	if opts.MoveConfigToUser && service.IsSystemConfigPath(opts.ConfigPath) {
		return nil
	}
	userConfig, _, _ := service.DefaultPaths()
	same, err := samePath(opts.ConfigPath, userConfig)
	if err != nil {
		return err
	}
	if !same {
		return fmt.Errorf("repair: Homebrew runs gitlab-runner with %s, not %s; pass --service NAME to give this config its own service", userConfig, opts.ConfigPath)
	}
	return nil
}

func needsElevation(before *inventory.Report, configPath string) bool {
	if before == nil {
		return false
	}
	for _, f := range before.Findings {
		if f.ConfigPath == configPath && f.Code == errdefs.CodeElevationRequired {
			return true
		}
	}
	if service.IsSystemConfigPath(configPath) && runtime.GOOS == "windows" {
		return !before.Elevated
	}
	return false
}

func inventoryHasElevated(before *inventory.Report) bool {
	return before != nil && before.Elevated
}

func isUnsupported(err error) bool {
	var de *errdefs.Error
	if errors.As(err, &de) {
		return de.Code == errdefs.CodeUnsupportedOS
	}
	return false
}

// PrintResult writes before/after summaries.
func PrintResult(w io.Writer, res *Result) {
	if res == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "backup: %s\n\n", res.BackupPath)
	_, _ = fmt.Fprintln(w, "before:")
	_ = inventory.Render(w, res.Before)
	_, _ = fmt.Fprintln(w, "\nafter:")
	_ = inventory.Render(w, res.After)
}
