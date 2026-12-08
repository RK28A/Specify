//go:build windows
// +build windows

package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	needsWindowlessExecutable = true
	guardRegistryKey          = `Software\Microsoft\Windows\CurrentVersion\Run`
	guardRegistryValue        = "SpicetifyGuard"
)

func windowlessExecutable(executable string) string {
	windowless := filepath.Join(filepath.Dir(executable), "spicetifyw.exe")
	if _, err := os.Stat(windowless); err != nil {
		return ""
	}
	return windowless
}

func enableGuardAutostart(executable string, args []string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, guardRegistryKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()

	return key.SetStringValue(guardRegistryValue, `"`+executable+`" `+strings.Join(args, " "))
}

func disableGuardAutostart() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, guardRegistryKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()

	if err := key.DeleteValue(guardRegistryValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func guardAutostartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, guardRegistryKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()

	value, _, err := key.GetStringValue(guardRegistryValue)
	return err == nil && value != ""
}
