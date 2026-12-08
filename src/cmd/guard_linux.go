//go:build linux
// +build linux

package cmd

import (
	"os"
	"path/filepath"
	"strings"
)

const needsWindowlessExecutable = false

var guardEntryEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`)

func windowlessExecutable(executable string) string {
	return ""
}

func guardEntryPath() string {
	folder := os.Getenv("XDG_CONFIG_HOME")
	if folder == "" {
		folder = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(folder, "autostart", "spicetify-guard.desktop")
}

func enableGuardAutostart(executable string, args []string) error {
	path := guardEntryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	entry := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=Spicetify Guard\n" +
		"Exec=\"" + guardEntryEscaper.Replace(executable) + "\" " + strings.Join(args, " ") + "\n" +
		"NoDisplay=true\n" +
		"X-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(path, []byte(entry), 0600)
}

func disableGuardAutostart() error {
	if err := os.Remove(guardEntryPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func guardAutostartEnabled() bool {
	_, err := os.Stat(guardEntryPath())
	return err == nil
}
