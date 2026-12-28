package cmd

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-ini/ini"
	"github.com/spicetify/cli/src/utils"
)

const (
	guardTick         = 3 * time.Second
	guardSettle       = 9 * time.Second
	guardLogMax       = 512 * 1024
	guardLoginGrace   = 3 * time.Minute
	guardBusyDelay    = 30 * time.Second
	guardUpdateEvery  = 6 * time.Hour
	guardUpdateTries  = 3
	guardUpdateLaunch = "resume"
	guardUpdateMarker = "guard.update"
	guardCleanDelay   = 30 * time.Second
)

var (
	guardUpdateDelay         = 20 * time.Second
	guardUpdateRetryDelays   = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}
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

type guardConfig struct {
	spotifyFolder string
	applied       bool
	with          string
	checkUpdate   bool
}

type guardState struct {
	version    string
	graceUntil time.Time
	announced  bool
}

type guardUpdate struct {
	version string
	archive string
	err     error
}

type guardUpdater struct {
	version   string
	directory string
	results   chan guardUpdate
	nextCheck time.Time
	failures  int
	busy      bool
	pending   *guardUpdate
	attempts  map[string]int
	blocked   string
}

func newGuardUpdater(version, directory string, now time.Time) *guardUpdater {
	return &guardUpdater{
		version:   version,
		directory: directory,
		results:   make(chan guardUpdate, 1),
		nextCheck: now.Add(guardUpdateDelay),
		attempts:  map[string]int{},
	}
}

func (u *guardUpdater) retry(now time.Time) {
	u.nextCheck = now.Add(guardUpdateRetryDelays[min(u.failures, len(guardUpdateRetryDelays)-1)])
	u.failures++
}

func (u *guardUpdater) poll(now time.Time, enabled bool) *guardUpdate {
	if u.pending != nil {
		return u.pending
	}

	select {
	case result := <-u.results:
		u.busy = false
		switch {
		case result.err != nil:
			if u.failures == 0 {
				guardLog("Cannot update Spicetify: %s", result.err.Error())
			}
			u.retry(now)
		case result.archive == "":
			u.failures = 0
			u.nextCheck = now.Add(guardUpdateEvery)
		default:
			u.failures = 0
			u.pending = &result
			return u.pending
		}
	default:
	}

	if u.busy || !enabled || !utils.IsReleaseVersion(u.version) || now.Before(u.nextCheck) {
		return nil
	}

	u.busy = true
	go u.check(u.blocked)
	return nil
}

func (u *guardUpdater) check(blocked string) {
	release, err := utils.FetchLatestRelease()
	if err != nil {
		u.results <- guardUpdate{err: err}
		return
	}

	version := release.Version()
	if version == blocked || !utils.IsNewerVersion(version, u.version) {
		u.results <- guardUpdate{}
		return
	}

	if !canInstallRelease(u.directory) {
		u.results <- guardUpdate{err: errors.New("cannot write to " + u.directory)}
		return
	}

	archive, err := downloadRelease(release)
	u.results <- guardUpdate{version: version, archive: archive, err: err}
}

func (u *guardUpdater) settle(installed bool, now time.Time) {
	update := u.pending
	u.pending = nil
	if installed || update == nil {
		return
	}

	u.attempts[update.version]++
	if u.attempts[update.version] >= guardUpdateTries {
		u.blocked = update.version
		u.nextCheck = now.Add(guardUpdateEvery)
		return
	}
	u.retry(now)
}

func Guard(version string, args []string) {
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
		guardRun(version, time.Now().Add(guardLoginGrace))
	case guardUpdateLaunch:
		guardRun(version, guardGrace(args[1:], time.Now()))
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

func guardBusy() bool {
	lock, err := utils.TryLock(guardFile("spicetify.lock"))
	if errors.Is(err, utils.ErrLocked) {
		return true
	}
	lock.Unlock()
	return false
}

func guardLaunch(executable string) (string, []string) {
	if executable == "" {
		if executable = selfExecutable(); executable == "" {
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
	return launchGuard(executable, "run")
}

func launchGuard(executable string, action ...string) bool {
	if guardRunning() {
		return true
	}

	executable, _ = guardLaunch(executable)
	if executable == "" {
		return false
	}

	command := exec.Command(executable, selfArgs(append([]string{"-q", "guard"}, action...)...)...)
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

func guardGrace(args []string, now time.Time) time.Time {
	if len(args) == 0 {
		return time.Time{}
	}

	seconds, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || seconds <= 0 {
		return time.Time{}
	}

	deadline := time.Unix(seconds, 0)
	if limit := now.Add(guardLoginGrace); deadline.After(limit) {
		return limit
	}
	return deadline
}

func guardRun(version string, graceUntil time.Time) {
	lock, err := utils.WaitLock(guardFile("guard.lock"), 2*time.Second)
	if err != nil {
		return
	}
	defer func() {
		lock.Unlock()
	}()
	defer func() {
		if failure := recover(); failure != nil {
			guardLog("Guard crashed: %v", failure)
		}
	}()

	executable := selfExecutable()
	directory := filepath.Dir(executable)
	updatable := version
	if executable == "" {
		updatable = ""
	}

	os.Chdir(spicetifyFolder)
	stopFile := guardFile("guard.stop")
	os.Remove(stopFile)

	if info, err := os.Stat(guardFile("guard.log")); err == nil && info.Size() > guardLogMax {
		os.Remove(guardFile("guard.log"))
	}
	guardLog("Guard started (v%s)", version)

	started := time.Now()
	state := guardState{version: version, graceUntil: graceUntil}
	updater := newGuardUpdater(updatable, directory, started)
	if installed := guardInstalledUpdate(); installed == version {
		os.Remove(guardFile(guardUpdateMarker))
	} else if installed != "" {
		updater.blocked = installed
		guardLog("Spicetify v%s was installed but v%s is running, it will not be installed again", installed, version)
	}

	watch := guardWatch{}
	cleanups := []time.Time{started, started.Add(guardCleanDelay)}
	for {
		if _, err := os.Stat(stopFile); err == nil {
			os.Remove(stopFile)
			guardLog("Guard stopped")
			return
		}

		if executable != "" && len(cleanups) > 0 && !time.Now().Before(cleanups[0]) && !guardBusy() {
			cleanReleaseLeftovers(directory)
			cleanups = cleanups[1:]
		}

		setting := guardCheck(&watch, &state)

		if update := updater.poll(time.Now(), setting.checkUpdate); update != nil {
			if installed, postponed := guardInstall(update, directory); !postponed {
				updater.settle(installed, time.Now())
				if installed {
					handover := []string{guardUpdateLaunch}
					if time.Now().Before(state.graceUntil) {
						handover = append(handover, strconv.FormatInt(state.graceUntil.Unix(), 10))
					}

					lock.Unlock()
					if launchGuard(executable, handover...) {
						return
					}
					if lock, err = utils.WaitLock(guardFile("guard.lock"), 2*time.Second); err != nil {
						return
					}
					updater.blocked = update.version
					guardLog("Cannot start the new guard, the current one keeps running")
				}
			}
		}

		time.Sleep(guardTick)
	}
}

func guardInstall(update *guardUpdate, directory string) (installed bool, postponed bool) {
	lock, err := utils.TryLock(guardFile("spicetify.lock"))
	if errors.Is(err, utils.ErrLocked) {
		return false, true
	}
	defer lock.Unlock()

	guardLog("Installing Spicetify v%s", update.version)
	if err == nil {
		err = installRelease(update.archive, directory)
	}
	discardRelease(update.archive)
	if err != nil {
		guardLog("Cannot install Spicetify v%s: %s", update.version, err.Error())
		return false, false
	}

	os.WriteFile(guardFile(guardUpdateMarker), []byte(update.version), 0600)
	guardLog("Spicetify was updated to v%s", update.version)
	return true, false
}

func guardInstalledUpdate() string {
	content, err := os.ReadFile(guardFile(guardUpdateMarker))
	if err != nil {
		return ""
	}

	version := strings.TrimSpace(string(content))
	if !utils.IsReleaseVersion(version) {
		return ""
	}
	return version
}

func guardSignature(setting guardConfig, appsFolder string) string {
	return installSignature(setting.spotifyFolder, appsFolder) + "with=" + setting.with
}

func guardCheck(watch *guardWatch, state *guardState) guardConfig {
	setting := guardSetting()
	if !setting.applied || setting.spotifyFolder == "" || isStorePath(setting.spotifyFolder) {
		*watch = guardWatch{}
		return setting
	}

	appsFolder := filepath.Join(setting.spotifyFolder, "Apps")
	packages := stockPackages(appsFolder)
	isRestored := len(packages) > 0
	isOutdated := utils.IsNewerVersion(state.version, setting.with)
	if !isRestored && !isOutdated {
		*watch = guardWatch{}
		state.announced = false
		return setting
	}

	now := time.Now()
	if !watch.due(guardSignature(setting, appsFolder), now) {
		return setting
	}

	if !isRestored && watch.failures >= len(guardRetryDelays) {
		return setting
	}

	if guardBusy() {
		return setting
	}

	if isRestored && !validPackages(packages) {
		guardLog("Spotify's original files cannot be read yet")
		watch.failed(guardSignature(setting, appsFolder), now)
		return setting
	}

	wasRunning := SpotifyRunning()
	if !isRestored && wasRunning && now.After(state.graceUntil) {
		if !state.announced {
			guardLog("Spicetify v%s will be applied once Spotify is closed", state.version)
			state.announced = true
		}
		watch.retryAt = now.Add(guardBusyDelay)
		return setting
	}
	state.announced = false

	if isRestored {
		guardLog("Spotify put its original files back, applying Spicetify again")
	} else {
		guardLog("Spicetify was updated to v%s, applying it again", state.version)
	}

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
	if err == nil && utils.IsNewerVersion(state.version, guardSetting().with) {
		err = errors.New("the previous version is still applied")
	}

	if err != nil {
		guardLog("Cannot apply Spicetify: %s", err.Error())
		isFirstAttempt := watch.failures == 0
		watch.failed(guardSignature(guardSetting(), appsFolder), time.Now())
		if wasRunning && isFirstAttempt {
			guardLog("Starting Spotify")
			runSelf("restart")
		}
		return setting
	}

	guardLog("Spicetify is applied")
	*watch = guardWatch{}

	if wasRunning || SpotifyRunning() {
		guardLog("Starting Spotify")
		if err := runSelf("restart"); err != nil {
			guardLog("Cannot start Spotify: %s", err.Error())
		}
	}
	return setting
}

func guardSetting() guardConfig {
	content, err := ini.LoadSources(
		ini.LoadOptions{
			IgnoreContinuation:  true,
			IgnoreInlineComment: true,
		},
		GetConfigPath())
	if err != nil {
		return guardConfig{}
	}

	return guardConfig{
		spotifyFolder: utils.ReplaceEnvVarsInString(content.Section("Setting").Key("spotify_path").String()),
		applied:       content.Section("Backup").Key("applied").MustBool(false),
		with:          content.Section("Backup").Key("with").String(),
		checkUpdate:   content.Section("Setting").Key("check_spicetify_update").MustBool(false),
	}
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
	executable := selfExecutable()
	if executable == "" {
		return errors.New("cannot locate the spicetify executable")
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
