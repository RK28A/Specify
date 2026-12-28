package cmd

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func writeArchive(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release.zip")
	output, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(output)
	for name, content := range files {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func expectFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, expected := range files {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(content) != expected {
			t.Errorf("%s holds %q, expected %q", name, content, expected)
		}
	}
}

func expectNoLeftovers(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".old") || entry.Name() == releaseStagingFolder {
			t.Errorf("leftover %s", entry.Name())
		}
	}
}

func releaseFiles(content string) map[string]string {
	files := map[string]string{}
	for _, name := range releaseExecutables() {
		files[name] = content
	}
	return files
}

func TestInstallReleaseReplacesFiles(t *testing.T) {
	directory := t.TempDir()
	installed := releaseFiles("old executable")
	installed["jsHelper/spicetifyWrapper.js"] = "old wrapper"
	installed["jsHelper/kept.js"] = "kept"
	installed["Themes/mine/user.css"] = "mine"
	writeFiles(t, directory, installed)

	release := releaseFiles("new executable")
	release["jsHelper/spicetifyWrapper.js"] = "new wrapper"
	release["jsHelper/adblock.js"] = "adblock"
	release["css-map.json"] = "{}"

	if err := installRelease(writeArchive(t, release), directory); err != nil {
		t.Fatal(err)
	}

	expected := releaseFiles("new executable")
	expected["jsHelper/spicetifyWrapper.js"] = "new wrapper"
	expected["jsHelper/adblock.js"] = "adblock"
	expected["jsHelper/kept.js"] = "kept"
	expected["Themes/mine/user.css"] = "mine"
	expected["css-map.json"] = "{}"
	expectFiles(t, directory, expected)
	expectNoLeftovers(t, directory)
}

func TestInstallReleaseIntoEmptyFolder(t *testing.T) {
	directory := t.TempDir()
	release := releaseFiles("new executable")
	release["jsHelper/adblock.js"] = "adblock"

	if err := installRelease(writeArchive(t, release), directory); err != nil {
		t.Fatal(err)
	}
	expectFiles(t, directory, release)
	expectNoLeftovers(t, directory)
}

func TestInstallReleaseNeedsTheExecutable(t *testing.T) {
	directory := t.TempDir()
	installed := releaseFiles("old executable")
	installed["jsHelper/spicetifyWrapper.js"] = "old wrapper"
	writeFiles(t, directory, installed)

	for _, missing := range releaseExecutables() {
		release := releaseFiles("new executable")
		release["jsHelper/spicetifyWrapper.js"] = "new wrapper"
		delete(release, missing)

		if err := installRelease(writeArchive(t, release), directory); err == nil {
			t.Fatalf("installed a release without %s", missing)
		}
		expectFiles(t, directory, installed)
		expectNoLeftovers(t, directory)
	}

	empty := releaseFiles("")
	if err := installRelease(writeArchive(t, empty), directory); err == nil {
		t.Fatal("installed a release with an empty executable")
	}
	expectFiles(t, directory, installed)
	expectNoLeftovers(t, directory)
}

func TestInstallReleaseRejectsBrokenArchive(t *testing.T) {
	directory := t.TempDir()
	installed := releaseFiles("old executable")
	writeFiles(t, directory, installed)

	archive := filepath.Join(t.TempDir(), "release.zip")
	if err := os.WriteFile(archive, []byte("not an archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installRelease(archive, directory); err == nil {
		t.Fatal("installed a broken archive")
	}

	expectFiles(t, directory, installed)
	expectNoLeftovers(t, directory)
}

func TestInstallReleaseRejectsEscapingPaths(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "install")
	installed := releaseFiles("old executable")
	writeFiles(t, directory, installed)

	release := releaseFiles("new executable")
	release["../../escaped.txt"] = "escaped"
	if err := installRelease(writeArchive(t, release), directory); err == nil {
		t.Fatal("installed an archive that writes outside of its folder")
	}

	expectFiles(t, directory, installed)
	if _, err := os.Stat(filepath.Join(filepath.Dir(directory), "escaped.txt")); err == nil {
		t.Fatal("a file was written outside of the folder")
	}
}

func TestSwapExecutablesRollsBack(t *testing.T) {
	previous := releaseRetryPause
	releaseRetryPause = 0
	defer func() { releaseRetryPause = previous }()

	directory := t.TempDir()
	staging := filepath.Join(directory, releaseStagingFolder)
	names := []string{"first", "second"}
	writeFiles(t, directory, map[string]string{"first": "old first", "second": "old second"})
	writeFiles(t, staging, map[string]string{"first": "new first", "second": "new second"})

	steps := [][2]string{
		{filepath.Join(directory, "first"), filepath.Join(directory, "first.old")},
		{filepath.Join(staging, "first"), filepath.Join(directory, "first")},
		{filepath.Join(directory, "second"), filepath.Join(directory, "second.old")},
		{filepath.Join(staging, "second"), filepath.Join(directory, "second")},
	}

	for index, step := range steps {
		refused := 0
		renameFile = func(from, to string) error {
			if from == step[0] && to == step[1] {
				refused++
				return errors.New("refused")
			}
			return os.Rename(from, to)
		}
		err := swapExecutables(staging, directory, names)
		renameFile = os.Rename

		if err == nil {
			t.Fatalf("no error when step %d fails", index+1)
		}
		if refused != releaseAttempts {
			t.Errorf("step %d was tried %d times, expected %d", index+1, refused, releaseAttempts)
		}
		expectFiles(t, directory, map[string]string{"first": "old first", "second": "old second"})
		for _, name := range names {
			if _, err := os.Stat(filepath.Join(directory, name+".old")); err == nil {
				t.Errorf("step %d left %s.old behind", index+1, name)
			}
		}
		writeFiles(t, staging, map[string]string{"first": "new first", "second": "new second"})
	}

	failures := 0
	renameFile = func(from, to string) error {
		if failures < releaseAttempts-1 {
			failures++
			return errors.New("busy")
		}
		return os.Rename(from, to)
	}
	err := swapExecutables(staging, directory, names)
	renameFile = os.Rename
	if err != nil {
		t.Fatal(err)
	}
	expectFiles(t, directory, map[string]string{"first": "new first", "second": "new second"})
}

func TestSwapExecutablesKeepsBusyBackup(t *testing.T) {
	directory := t.TempDir()
	staging := filepath.Join(directory, releaseStagingFolder)
	writeFiles(t, directory, map[string]string{"first": "old", "first.old/busy": "busy"})
	writeFiles(t, staging, map[string]string{"first": "new"})

	if err := swapExecutables(staging, directory, []string{"first"}); err != nil {
		t.Fatal(err)
	}
	expectFiles(t, directory, map[string]string{"first": "new", "first.old/busy": "busy"})
}

func TestCleanReleaseLeftovers(t *testing.T) {
	directory := t.TempDir()
	name := releaseExecutables()[0]
	writeFiles(t, directory, map[string]string{
		name:                        "current",
		name + ".old":               "old",
		name + ".old.123":           "older",
		"jsHelper/adblock.js.old":   "kept",
		releaseStagingFolder + "/x": "staged",
	})

	cleanReleaseLeftovers(directory)

	expectFiles(t, directory, map[string]string{name: "current", "jsHelper/adblock.js.old": "kept"})
	expectNoLeftovers(t, directory)
}

func TestDiscardRelease(t *testing.T) {
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"download/release.zip": "archive", "kept.txt": "kept"})

	discardRelease("")
	discardRelease(filepath.Join(folder, "download", "release.zip"))
	if _, err := os.Stat(filepath.Join(folder, "download")); err == nil {
		t.Error("the download folder is still there")
	}
	expectFiles(t, folder, map[string]string{"kept.txt": "kept"})

	writeFiles(t, folder, map[string]string{"shared/release.zip": "archive", "shared/other.txt": "other"})
	discardRelease(filepath.Join(folder, "shared", "release.zip"))
	expectFiles(t, folder, map[string]string{"shared/other.txt": "other"})
}

func TestCanInstallRelease(t *testing.T) {
	directory := t.TempDir()
	if !canInstallRelease(directory) {
		t.Error("cannot install into a writable folder")
	}
	if canInstallRelease(filepath.Join(directory, "missing")) {
		t.Error("can install into a missing folder")
	}
	entries, _ := os.ReadDir(directory)
	if len(entries) != 0 {
		t.Errorf("left %d files behind", len(entries))
	}
}

func TestReleaseAssetName(t *testing.T) {
	name := releaseAssetName("2.46.9")
	if !strings.HasPrefix(name, "spicetify-2.46.9-"+runtime.GOOS+"-") {
		t.Errorf("unexpected name %q", name)
	}
	if runtime.GOOS == "windows" != strings.HasSuffix(name, ".zip") {
		t.Errorf("unexpected archive type %q", name)
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" && name != "spicetify-2.46.9-linux-amd64.tar.gz" {
		t.Errorf("unexpected name %q", name)
	}
}

func TestDownloadFile(t *testing.T) {
	content := []byte("release archive")
	sum := sha256.Sum256(content)
	digest := "sha256:" + hex.EncodeToString(sum[:])
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/release.zip" {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		writer.Write(content)
	}))
	defer server.Close()

	folder := t.TempDir()
	location := filepath.Join(folder, "release.zip")
	expectOnly := func(expected ...string) {
		t.Helper()
		entries, _ := os.ReadDir(folder)
		names := []string{}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		if strings.Join(names, ",") != strings.Join(expected, ",") {
			t.Errorf("folder holds %v, expected %v", names, expected)
		}
	}

	for _, accepted := range []string{digest, strings.ToUpper(digest[:7]) + strings.ToUpper(digest[7:]), ""} {
		accepted = strings.Replace(accepted, "SHA256:", "sha256:", 1)
		os.Remove(location)
		if err := downloadFile(server.URL+"/release.zip", location, accepted); err != nil {
			t.Fatalf("digest %q: %v", accepted, err)
		}
		expectFiles(t, folder, map[string]string{"release.zip": string(content)})
		expectOnly("release.zip")
	}

	if err := os.WriteFile(location, []byte("previous download"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := downloadFile(server.URL+"/release.zip", location, "sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("accepted a file that does not match its checksum")
	}
	expectFiles(t, folder, map[string]string{"release.zip": "previous download"})
	expectOnly("release.zip")

	if err := downloadFile(server.URL+"/missing.zip", location, ""); err == nil {
		t.Fatal("accepted a missing file")
	}
	expectOnly("release.zip")

	server.Close()
	if err := downloadFile(server.URL+"/release.zip", location, ""); err == nil {
		t.Fatal("accepted a failed download")
	}
	expectOnly("release.zip")
}

func TestGuardUpdaterSchedule(t *testing.T) {
	previous := spicetifyFolder
	spicetifyFolder = t.TempDir()
	defer func() { spicetifyFolder = previous }()

	start := time.Now()
	updater := newGuardUpdater("2.46.8", t.TempDir(), start)
	if !updater.nextCheck.Equal(start.Add(guardUpdateDelay)) {
		t.Fatal("the first check is not delayed")
	}
	if updater.poll(start, false) != nil || updater.busy {
		t.Fatal("checked although checks are turned off")
	}
	if development := newGuardUpdater("Dev", t.TempDir(), start); development.poll(start.Add(guardUpdateEvery), true) != nil || development.busy {
		t.Fatal("a development build checked for updates")
	}

	now := start.Add(time.Hour)
	for attempt, delay := range append(guardUpdateRetryDelays, guardUpdateRetryDelays[len(guardUpdateRetryDelays)-1]) {
		updater.busy = true
		updater.results <- guardUpdate{err: errors.New("offline")}
		if updater.poll(now, false) != nil {
			t.Fatal("a failed check produced an update")
		}
		if updater.busy || updater.failures != attempt+1 || !updater.nextCheck.Equal(now.Add(delay)) {
			t.Fatalf("attempt %d: busy=%v failures=%d next=%v", attempt, updater.busy, updater.failures, updater.nextCheck.Sub(now))
		}
	}

	updater.busy = true
	updater.results <- guardUpdate{}
	if updater.poll(now, false) != nil || updater.failures != 0 || !updater.nextCheck.Equal(now.Add(guardUpdateEvery)) {
		t.Fatal("an up-to-date result did not schedule the next regular check")
	}

	for attempt := 1; attempt <= guardUpdateTries; attempt++ {
		updater.busy = true
		updater.results <- guardUpdate{version: "2.46.9", archive: "archive"}
		update := updater.poll(now, false)
		if update == nil || update.version != "2.46.9" || updater.poll(now, false) != update {
			t.Fatal("a downloaded update is not kept until it is settled")
		}
		updater.settle(false, now)
		if updater.pending != nil {
			t.Fatal("a settled update is still pending")
		}
		if isBlocked := updater.blocked == "2.46.9"; isBlocked != (attempt == guardUpdateTries) {
			t.Fatalf("attempt %d: blocked=%v", attempt, isBlocked)
		}
	}
	if !updater.nextCheck.Equal(now.Add(guardUpdateEvery)) {
		t.Fatal("a blocked version does not wait for the next regular check")
	}

	updater.busy = true
	updater.results <- guardUpdate{version: "2.46.10", archive: "archive"}
	if updater.poll(now, false) == nil {
		t.Fatal("a newer version is not offered after a blocked one")
	}
	updater.settle(true, now)
	if updater.pending != nil || updater.blocked != "2.46.9" || updater.attempts["2.46.10"] != 0 {
		t.Fatal("an installed update was counted as a failure")
	}
}

func TestGuardGrace(t *testing.T) {
	now := time.Unix(1800000000, 0)
	inside := now.Add(guardLoginGrace / 2)
	cases := []struct {
		args     []string
		expected time.Time
	}{
		{nil, time.Time{}},
		{[]string{""}, time.Time{}},
		{[]string{"soon"}, time.Time{}},
		{[]string{"0"}, time.Time{}},
		{[]string{"-5"}, time.Time{}},
		{[]string{strconv.FormatInt(inside.Unix(), 10)}, inside},
		{[]string{strconv.FormatInt(now.Add(-time.Hour).Unix(), 10)}, now.Add(-time.Hour)},
		{[]string{strconv.FormatInt(now.Add(24*time.Hour).Unix(), 10)}, now.Add(guardLoginGrace)},
		{[]string{"99999999999999999999"}, time.Time{}},
	}

	for _, test := range cases {
		if actual := guardGrace(test.args, now); !actual.Equal(test.expected) {
			t.Errorf("guardGrace(%q) = %v, expected %v", test.args, actual, test.expected)
		}
	}
}

func TestGuardInstalledUpdate(t *testing.T) {
	previous := spicetifyFolder
	spicetifyFolder = t.TempDir()
	defer func() { spicetifyFolder = previous }()

	if guardInstalledUpdate() != "" {
		t.Error("an update is reported without a marker")
	}
	for content, expected := range map[string]string{"2.46.9": "2.46.9", " 2.46.9\n": "2.46.9", "": "", "Dev": "", "2.46": "", "../2.46.9": ""} {
		if err := os.WriteFile(guardFile(guardUpdateMarker), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if actual := guardInstalledUpdate(); actual != expected {
			t.Errorf("marker %q gives %q, expected %q", content, actual, expected)
		}
	}
}
