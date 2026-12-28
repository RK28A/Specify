package cmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/spicetify/cli/src/utils"
)

var guardStopped bool

func Update(currentVersion string) bool {
	release, err := utils.FetchLatestRelease()
	if err != nil {
		utils.PrintError("Cannot fetch latest release info")
		utils.PrintError(err.Error())
		return false
	}

	tagName := release.Version()
	if currentVersion == tagName {
		utils.PrintSuccess("Spicetify is up-to-date.")
		return false
	}

	utils.PrintInfo("Latest release: " + tagName)

	executable := selfExecutable()
	if executable == "" {
		utils.Fatal(errors.New("cannot locate the spicetify executable"))
	}

	spinner, _ := utils.Spinner.Start("Downloading Spicetify")
	archive, err := downloadRelease(release)
	if err != nil {
		spinner.Fail("Failed to download Spicetify")
		utils.Fatal(err)
	}
	spinner.Success("Downloaded Spicetify")

	guardStopped = stopGuard()
	unlock := LockOperations()
	err = installRelease(archive, filepath.Dir(executable))
	unlock()
	discardRelease(archive)
	if err != nil {
		ResumeGuard()
		permissionError(err)
	}

	cleanReleaseLeftovers(filepath.Dir(executable))
	utils.PrintSuccess("Successfully updated Spicetify to v" + tagName)
	return true
}

func ReapplyAfterUpdate(flags []string) error {
	executable := selfExecutable()
	if executable == "" {
		return errors.New("cannot locate the spicetify executable")
	}

	command := exec.Command(executable, slices.Concat(flags, []string{"auto"})...)
	command.Stdin = os.Stdin
	command.Stderr = os.Stderr
	if os.Stdout != nil {
		command.Stdout = os.Stdout
	}
	return command.Run()
}

func ResumeGuard() {
	if !guardStopped {
		return
	}
	guardStopped = false
	startGuard(selfExecutable())
}

func permissionError(err error) {
	utils.PrintInfo("If fatal error is \"Permission denied\", please check read/write permission of spicetify executable directory.")
	utils.PrintInfo("However, if you used a package manager to install spicetify, please upgrade by using the same package manager.")
	utils.Fatal(err)
}
