//go:build darwin

package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/behaviorengineering/gitvalet/pkg/gitexec"
)

func darwinLaunchdOwnerships(ctx context.Context, exec gitexec.Exec) []Ownership {
	var out []Ownership
	login, _ := LoginUser(exec)
	userConfig, _, _ := DefaultPaths()
	for _, dir := range []string{
		filepath.Join(userHome(), "Library", "LaunchAgents"),
		"/Library/LaunchAgents",
		systemLaunchDaemons,
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".plist") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".plist")
			if !IsRunnerServiceName(name) {
				continue
			}
			path := filepath.Join(dir, e.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			parsed := parseLaunchdPlist(data)
			cfg := parsed.ConfigPath
			if cfg == "" {
				cfg = configPathFromPlistLegacy(data)
			}
			cmd := SanitizeCommand(joinArgv(parsed.Argv))
			logon := login
			if dir == systemLaunchDaemons {
				logon = "root"
			}
			state, processUp := launchdStateAndProcess(ctx, exec, name)
			role := ClassifyRole(name, kindLaunchd, cmd)
			if cfg == "" && role == RoleSupervisor {
				cfg = launchdDefaultConfig(dir, userConfig)
			}
			out = append(out, Ownership{
				ServiceName: name,
				State:       state,
				LogonUser:   logon,
				ConfigPath:  cfg,
				Kind:        kindLaunchd,
				UnitPath:    path,
				Command:     cmd,
				MatchReason: MatchReasonForLaunchd(name),
				Role:        role,
				ProcessUp:   processUp,
			})
		}
	}
	return out
}

func configPathFromPlistLegacy(data []byte) string {
	s := string(data)
	idx := strings.Index(s, "--config")
	if idx < 0 {
		return ""
	}
	rest := s[idx+len("--config"):]
	for _, part := range strings.FieldsFunc(rest, func(r rune) bool {
		return r == '<' || r == '>' || r == '\n' || r == '\t'
	}) {
		part = strings.TrimSpace(part)
		if strings.HasSuffix(part, ".toml") {
			return part
		}
	}
	return ""
}

func launchdStateAndProcess(ctx context.Context, exec gitexec.Exec, label string) (state string, processUp bool) {
	out, err := exec.Run(ctx, "launchctl", "list")
	if err != nil {
		return stateUnknown, false
	}
	return parseLaunchctlList(string(out), label)
}

func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
