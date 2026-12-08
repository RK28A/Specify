package cmd

import (
	"os"

	backupstatus "github.com/spicetify/cli/src/status/backup"
	spotifystatus "github.com/spicetify/cli/src/status/spotify"
)

// Auto checks Spotify state, re-backup and apply if needed, then launch
// Spotify client normally.
func Auto(spicetifyVersion string) {
	spotStat := spotifystatus.Get(appPath)
	backStat := backupstatus.Get(appPath, backupFolder)
	isCurrent := backupSection.Key("with").MustString("") == spicetifyVersion
	isRebuilt := false

	if !isAppX && spotStat.IsApplied() && backStat.IsBackuped() && !isCurrent {
		restoreApps()
		spotStat = spotifystatus.Get(appPath)
	}

	if spotStat.IsBackupable() && (!backStat.IsBackuped() || !isCurrent) {
		Backup(spicetifyVersion, true)
		backStat = backupstatus.Get(appPath, backupFolder)
		isRebuilt = true
	}

	if !backStat.IsBackuped() {
		os.Exit(1)
	}

	if isAppX {
		spotStat = spotifystatus.Get(appDestPath)
	}

	if isRebuilt || !spotStat.IsApplied() {
		CheckStates()
		InitSetting()
		Apply(spicetifyVersion)
	}

	setApplied(true)
}
