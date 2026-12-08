//go:build !windows && !linux
// +build !windows,!linux

package cmd

const needsWindowlessExecutable = false

func windowlessExecutable(executable string) string {
	return ""
}

func enableGuardAutostart(executable string, args []string) error {
	return errAutostartNotSupported
}

func disableGuardAutostart() error {
	return errAutostartNotSupported
}

func guardAutostartEnabled() bool {
	return false
}
