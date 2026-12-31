//go:build windows

package install

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

// refreshPath adds the PATH entries saved in the registry to this process.
// winget writes the folder of a new tool there, and a process that is already
// running keeps the PATH it started with.
func refreshPath() error {
	path := os.Getenv("PATH")
	for _, src := range []struct {
		root registry.Key
		key  string
	}{
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
		{registry.CURRENT_USER, `Environment`},
	} {
		saved, err := registryPath(src.root, src.key)
		if err != nil {
			return fmt.Errorf("install: read saved PATH: %w", err)
		}
		path = mergePath(path, saved, string(os.PathListSeparator))
	}
	return os.Setenv("PATH", path)
}

func registryPath(root registry.Key, key string) (string, error) {
	k, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer func() { _ = k.Close() }()
	value, _, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return registry.ExpandString(value)
}
