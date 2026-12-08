package cmd

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/go-ini/ini"
	"github.com/spicetify/cli/src/utils"
)

const (
	guardTick   = 3 * time.Second
	guardSettle = 9 * time.Second
	guardLogMax = 512 * 1024
)

var (
	guardRetryDelays         = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute}
	guardWatchedTypes        = []string{".spa", ".exe", ".dll", ".pak", ".bin", ".dat", ".so"}
	errAutostartNotSupported = errors.New("starting with your session is not supported on this system")
	bypassAdmin              bool
)

func SetAdminBypass(bypass bool) {
	bypassAdmin = bypass
}

func selfArgs(args ...string) []string {
	if bypassAdmin {
		return append([]string{"--bypass-admin"}, args...)
	}
	return args
}

type guardWatch struct {
	signature string
	stableAt  time.Time
	retryAt   time.Time
	failures  int
}

func (w *guardWatch) due(signature string, now time.Time) bool {
	if signature != w.signature {
		*w = guardWatch{signature: signature, stableAt: now}
		return false
	}
	return now.Sub(w.stableAt) >= guardSettle && !now.Before(w.retryAt)
}

func (w *guardWatch) failed(signature string, now time.Time) {
	delay := guardRetryDelays[min(w.failures, len(guardRetryDelays)-1)]
	w.signature = signature
	w.stableAt = now
	w.retryAt = now.Add(delay)
	w.failures++
}

func Guard(args []string) {
	action := ""
	if len(args) > 0 {
		action = args[0]
	}

	switch action {
	case "on":
		guardOn()
	case "off":
		guardOff()
	case "status":
		guardStatus()
	case "start":
		startGuard("")
	case "run":
		guardRun()
	default:
		utils.PrintError(`Invalid parameter. It has to be "on", "off" or "status".`)
		os.Exit(1)
	}
}

func guardOn() {
	if isStorePath(settingSection.Key("spotify_path").String()) {
		utils.PrintError("The guard does not support the Microsoft Store version of Spotify")
		os.Exit(1)
	}

	executable, args := guardLaunch("")
	if executable == "" {
		utils.PrintError("Cannot locate the spicetify executable")
		os.Exit(1)
	}

	if err := enableGuardAutostart(executable, args); err != nil {
		utils.PrintWarning("The guard will not start with your session: " + err.Error())
	}

	if !startGuard("") {
		utils.PrintError("Cannot start the guard")
		os.Exit(1)
	}

	utils.PrintSuccess("Guard is on. Spicetify is applied again whenever Spotify puts its original files back")
}

func guardOff() {
	if err := disableGuardAutostart(); err != nil && !errors.Is(err, errAutostartNotSupported) {
		utils.PrintWarning("Cannot stop the guard from starting with your session: " + err.Error())
	}

	stopGuard()
	utils.PrintSuccess("Guard is off")
}

func guardStatus() {
	if guardAutostartEnabled() {
		utils.PrintInfo("Guard starts with your session")
	} else {
		utils.PrintInfo("Guard does not start with your session")
	}

	if guardRunning() {
		utils.PrintInfo("Guard is running")
	} else {
		utils.PrintInfo("Guard is not running")
	}
}

func guardFile(name string) string {
	return filepath.Join(spicetifyFolder, name)
}

func guardRunning() bool {
	lock, err := utils.TryLock(guardFile("guard.lock"))
	if errors.Is(err, utils.ErrLocked) {
		return true
	}
	lock.Unlock()
	return false
}

func guardLaunch(executable string) (string, []string) {
	if executable == "" {
		var err error
		if executable, err = os.Executable(); err != nil {
			return "", nil
		}
	}

	if windowless := windowlessExecutable(executable); windowless != "" {
		return windowless, selfArgs("-q", "guard", "run")
	}
	if needsWindowlessExecutable {
		return executable, selfArgs("-q", "guard", "start")
	}
	return executable, selfArgs("-q", "guard", "run")
}

func startGuard(executable string) bool {
	if guardRunning() {
		return true
	}

	executable, _ = guardLaunch(executable)
	if executable == "" {
		return false
	}

	command := exec.Command(executable, selfArgs("-q", "guard", "run")...)
	utils.Detach(command)
	if err := command.Start(); err != nil {
		return false
	}
	command.Process.Release()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if guardRunning() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func stopGuard() bool {
	if !guardRunning() {
		return false
	}

	stopFile := guardFile("guard.stop")
	os.WriteFile(stopFile, nil, 0600)

	deadline := time.Now().Add(2 * time.Minute)
	for guardRunning() {
		if !time.Now().Before(deadline) {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}

	os.Remove(stopFile)
	return true
}

func guardRun() {
	lock, err := utils.WaitLock(guardFile("guard.lock"), 2*time.Second)
	if err != nil {
		return
	}
	defer lock.Unlock()
	defer func() {
		if failure := recover(); failure != nil {
			guardLog("Guard crashed: %v", failure)
		}
	}()

	os.Chdir(spicetifyFolder)
	stopFile := guardFile("guard.stop")
	os.Remove(stopFile)

	if info, err := os.Stat(guardFile("guard.log")); err == nil && info.Size() > guardLogMax {
		os.Remove(guardFile("guard.log"))
	}
	guardLog("Guard started")

	watch := guardWatch{}
	for {
		if _, err := os.Stat(stopFile); err == nil {
			os.Remove(stopFile)
			guardLog("Guard stopped")
			return
		}

		guardCheck(&watch)
		time.Sleep(guardTick)
	}
}

func guardCheck(watch *guardWatch) {
	spotifyFolder, isApplied := guardSetting()
	if !isApplied || spotifyFolder == "" || isStorePath(spotifyFolder) {
		*watch = guardWatch{}
		return
	}

	appsFolder := filepath.Join(spotifyFolder, "Apps")
	packages := stockPackages(appsFolder)
	if len(packages) == 0 {
		*watch = guardWatch{}
		return
	}

	if !watch.due(installSignature(spotifyFolder, appsFolder), time.Now()) {
		return
	}

	if !validPackages(packages) {
		guardLog("Spotify's original files cannot be read yet")
		watch.failed(installSignature(spotifyFolder, appsFolder), time.Now())
		return
	}

	guardLog("Spotify put its original files back, applying Spicetify again")
	wasRunning := SpotifyRunning()
	if wasRunning && watch.failures == 0 {
		guardLog("Closing Spotify")
		SpotifyKill()
		deadline := time.Now().Add(5 * time.Second)
		for SpotifyRunning() && time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
		}
	}

	err := runSelf("auto", "-n")
	if err == nil && len(stockPackages(appsFolder)) > 0 {
		err = errors.New("original files are still in place")
	}

	if err != nil {
		guardLog("Cannot apply Spicetify: %s", err.Error())
		isFirstAttempt := watch.failures == 0
		watch.failed(installSignature(spotifyFolder, appsFolder), time.Now())
		if wasRunning && isFirstAttempt {
			guardLog("Starting Spotify")
			runSelf("restart")
		}
		return
	}

	guardLog("Spicetify is applied")
	*watch = guardWatch{}

	if wasRunning || SpotifyRunning() {
		guardLog("Starting Spotify")
		if err := runSelf("restart"); err != nil {
			guardLog("Cannot start Spotify: %s", err.Error())
		}
	}
}

func guardSetting() (string, bool) {
	content, err := ini.LoadSources(
		ini.LoadOptions{
			IgnoreContinuation:  true,
			IgnoreInlineComment: true,
		},
		GetConfigPath())
	if err != nil {
		return "", false
	}

	spotifyFolder := utils.ReplaceEnvVarsInString(content.Section("Setting").Key("spotify_path").String())
	isApplied := content.Section("Backup").Key("applied").MustBool(false)
	return spotifyFolder, isApplied
}

func isStorePath(path string) bool {
	return strings.Contains(path, "SpotifyAB.SpotifyMusic")
}

func stockPackages(appsFolder string) []string {
	entries, err := os.ReadDir(appsFolder)
	if err != nil {
		return nil
	}

	packages := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".spa") {
			packages = append(packages, filepath.Join(appsFolder, entry.Name()))
		}
	}
	return packages
}

func validPackages(packages []string) bool {
	for _, path := range packages {
		archive, err := zip.OpenReader(path)
		if err != nil {
			return false
		}
		archive.Close()
	}
	return true
}

func installSignature(folders ...string) string {
	var signature strings.Builder
	for _, folder := range folders {
		entries, err := os.ReadDir(folder)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || !slices.Contains(guardWatchedTypes, strings.ToLower(filepath.Ext(entry.Name()))) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			fmt.Fprintf(&signature, "%s|%d|%d\n", filepath.Join(folder, entry.Name()), info.Size(), info.ModTime().UnixNano())
		}
	}
	return signature.String()
}

func runSelf(args ...string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}

	command := exec.Command(executable, selfArgs(args...)...)
	utils.HideWindow(command)

	if output, err := os.OpenFile(guardFile("guard.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600); err == nil {
		defer output.Close()
		command.Stdout = output
		command.Stderr = output
	}

	return command.Run()
}

func guardLog(format string, args ...any) {
	output, err := os.OpenFile(guardFile("guard.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer output.Close()

	fmt.Fprintf(output, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}
