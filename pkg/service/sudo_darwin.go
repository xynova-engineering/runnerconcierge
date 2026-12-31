//go:build darwin

package service

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/behaviorengineering/gitvalet/pkg/gitexec"
)

// sudoPath is absolute so that a different sudo on PATH never gets the password.
const sudoPath = "/usr/bin/sudo"

func darwinRunSudo(ctx context.Context, cli gitexec.Exec, bin string, args ...string) error {
	sudoArgs := append([]string{"-n", bin}, args...)
	if _, err := cli.Run(ctx, sudoPath, sudoArgs...); err == nil {
		return nil
	}
	pw := strings.TrimSpace(os.Getenv("E2E_LIVE_SUDO_PASSWORD"))
	if pw == "" {
		pw = strings.TrimSpace(os.Getenv("RUNNERCONCIERGE_SUDO_PASSWORD"))
	}
	if pw == "" {
		_, err := cli.Run(ctx, sudoPath, sudoArgs...)
		return err
	}
	cmd := exec.CommandContext(ctx, sudoPath, "-S", bin)
	cmd.Args = append(cmd.Args, args...)
	cmd.Stdin = strings.NewReader(pw + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	return cmd.Run()
}
