package cmd

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/spicetify/cli/src/utils"
)

func LockOperations() func() {
	path := filepath.Join(spicetifyFolder, "spicetify.lock")
	lock, err := utils.TryLock(path)
	if errors.Is(err, utils.ErrLocked) {
		utils.PrintInfo("Another spicetify process is working, waiting for it to finish")
		lock, err = utils.WaitLock(path, 5*time.Minute)
		if errors.Is(err, utils.ErrLocked) {
			utils.PrintWarning("The other spicetify process is still working, continuing anyway")
		}
	}
	return lock.Unlock
}
