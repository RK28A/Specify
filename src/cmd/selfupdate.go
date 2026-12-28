package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spicetify/cli/src/utils"
)

const (
	releaseDownloadTimeout = 10 * time.Minute
	releaseMaxSize         = 512 << 20
	releaseStagingFolder   = ".spicetify-update"
	releaseAttempts        = 3
)

var (
	selfPath          string
	selfPathOnce      sync.Once
	renameFile        = os.Rename
	releaseRetryPause = 500 * time.Millisecond
)

func selfExecutable() string {
	selfPathOnce.Do(func() {
		path, err := os.Executable()
		if err != nil {
			return
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		selfPath = path
	})
	return selfPath
}

func releaseAssetName(version string) string {
	name := "spicetify-" + version + "-" + runtime.GOOS + "-"
	switch {
	case runtime.GOARCH == "386" && runtime.GOOS == "windows":
		name += "x32"
	case runtime.GOARCH == "arm64":
		name += "arm64"
	case runtime.GOOS == "windows":
		name += "x64"
	default:
		name += "amd64"
	}

	if runtime.GOOS == "windows" {
		return name + ".zip"
	}
	return name + ".tar.gz"
}

func releaseExecutables() []string {
	if runtime.GOOS == "windows" {
		return []string{"spicetify.exe", "spicetifyw.exe"}
	}
	return []string{"spicetify"}
}

func downloadRelease(release utils.GithubRelease) (string, error) {
	version := release.Version()
	name := releaseAssetName(version)
	folder, err := os.MkdirTemp("", "spicetify-update-")
	if err != nil {
		return "", err
	}

	location := filepath.Join(folder, name)
	if err := downloadFile(utils.ReleaseAssetURL(version, name), location, release.Digest(name)); err != nil {
		os.Remove(folder)
		return "", err
	}
	return location, nil
}

func discardRelease(archive string) {
	if archive == "" {
		return
	}
	os.Remove(archive)
	os.Remove(filepath.Dir(archive))
}

func downloadFile(url, location, digest string) error {
	client := http.Client{Timeout: releaseDownloadTimeout}
	response, err := client.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected HTTP status: %s for %s", response.Status, url)
	}

	partial := location + ".part"
	output, err := os.Create(partial)
	if err != nil {
		return err
	}

	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(output, hash), io.LimitReader(response.Body, releaseMaxSize))
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(partial)
		return err
	}

	if expected, found := strings.CutPrefix(digest, "sha256:"); found {
		if !strings.EqualFold(expected, hex.EncodeToString(hash.Sum(nil))) {
			os.Remove(partial)
			return errors.New("the downloaded file does not match the checksum of the release")
		}
	}

	os.Remove(location)
	if err := os.Rename(partial, location); err != nil {
		os.Remove(partial)
		return err
	}
	return nil
}

func extractRelease(archive, destination string) error {
	if strings.HasSuffix(archive, ".zip") {
		return utils.Unzip(archive, destination)
	}
	return exec.Command("tar", "-xzf", archive, "-C", destination).Run()
}

func installRelease(archive, directory string) error {
	staging := filepath.Join(directory, releaseStagingFolder)
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	if err := os.MkdirAll(staging, 0700); err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	if err := extractRelease(archive, staging); err != nil {
		return err
	}

	executables := releaseExecutables()
	for _, name := range executables {
		if info, err := os.Stat(filepath.Join(staging, name)); err != nil || info.IsDir() || info.Size() == 0 {
			return errors.New("the release does not hold " + name)
		}
	}

	entries, err := os.ReadDir(staging)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if slices.Contains(executables, entry.Name()) {
			continue
		}

		source := filepath.Join(staging, entry.Name())
		err := retryRelease(func() error {
			if entry.IsDir() {
				return utils.Copy(source, filepath.Join(directory, entry.Name()), true, nil)
			}
			return utils.CopyFile(source, directory)
		})
		if err != nil {
			return err
		}
	}

	return swapExecutables(staging, directory, executables)
}

func retryRelease(action func() error) error {
	var err error
	for attempt := 0; attempt < releaseAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(releaseRetryPause)
		}
		if err = action(); err == nil {
			return nil
		}
	}
	return err
}

func renameRetry(from, to string) error {
	return retryRelease(func() error {
		return renameFile(from, to)
	})
}

func swapExecutables(staging, directory string, names []string) error {
	type swap struct {
		target    string
		backup    string
		hadTarget bool
	}

	done := []swap{}
	rollback := func() {
		for _, item := range slices.Backward(done) {
			os.Remove(item.target)
			if item.hadTarget {
				renameFile(item.backup, item.target)
			}
		}
	}

	for _, name := range names {
		staged := filepath.Join(staging, name)
		if _, err := os.Stat(staged); err != nil {
			continue
		}

		target := filepath.Join(directory, name)
		backup := target + ".old"
		if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
			backup = fmt.Sprintf("%s.old.%d", target, time.Now().UnixNano())
		}

		hadTarget := false
		if _, err := os.Stat(target); err == nil {
			if err := renameRetry(target, backup); err != nil {
				rollback()
				return err
			}
			hadTarget = true
		}

		if err := renameRetry(staged, target); err != nil {
			if hadTarget {
				renameFile(backup, target)
			}
			rollback()
			return err
		}
		done = append(done, swap{target: target, backup: backup, hadTarget: hadTarget})
	}

	for _, item := range done {
		os.Remove(item.backup)
	}
	return nil
}

func cleanReleaseLeftovers(directory string) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, name := range releaseExecutables() {
			if strings.HasPrefix(entry.Name(), name+".old") {
				os.Remove(filepath.Join(directory, entry.Name()))
			}
		}
	}
	os.RemoveAll(filepath.Join(directory, releaseStagingFolder))
}

func canInstallRelease(directory string) bool {
	probe, err := os.CreateTemp(directory, ".spicetify-probe-*")
	if err != nil {
		return false
	}
	probe.Close()
	os.Remove(probe.Name())
	return true
}
