//go:build !windows

package install

// refreshPath does nothing here: only winget changes PATH behind a running process.
func refreshPath() error { return nil }
