package cmd

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGuardWatchWaitsForStableFiles(t *testing.T) {
	watch := guardWatch{}
	start := time.Now()

	if watch.due("a", start) {
		t.Fatal("acted on the first sight of new files")
	}
	if watch.due("a", start.Add(guardSettle-time.Second)) {
		t.Fatal("acted before the files settled")
	}
	if watch.due("b", start.Add(guardSettle)) {
		t.Fatal("acted while the files were still changing")
	}
	if watch.due("b", start.Add(guardSettle+time.Second)) {
		t.Fatal("did not restart the wait after a change")
	}
	if !watch.due("b", start.Add(2*guardSettle)) {
		t.Fatal("did not act once the files settled")
	}
}

func TestGuardWatchBacksOffAfterFailure(t *testing.T) {
	watch := guardWatch{}
	start := time.Now()
	watch.due("a", start)

	now := start.Add(guardSettle)
	for attempt, delay := range append(guardRetryDelays, guardRetryDelays[len(guardRetryDelays)-1]) {
		if !watch.due("a", now) {
			t.Fatalf("attempt %d was not due", attempt)
		}
		watch.failed("a", now)
		if watch.due("a", now.Add(delay-time.Second)) {
			t.Fatalf("attempt %d retried before its delay", attempt)
		}
		now = now.Add(delay)
	}

	watch.due("b", now)
	if watch.failures != 0 || !watch.due("b", now.Add(guardSettle)) {
		t.Fatal("new files did not clear the delay")
	}
}

func TestInstallSignature(t *testing.T) {
	folder := t.TempDir()
	apps := filepath.Join(folder, "Apps")
	os.Mkdir(apps, 0700)
	os.WriteFile(filepath.Join(folder, "Spotify.exe"), []byte("a"), 0600)
	os.WriteFile(filepath.Join(folder, "prefs"), []byte("a"), 0600)
	os.WriteFile(filepath.Join(apps, "xpui.spa"), []byte("a"), 0600)

	before := installSignature(folder, apps)
	if !strings.Contains(before, "Spotify.exe") || !strings.Contains(before, "xpui.spa") || strings.Contains(before, "prefs") {
		t.Fatalf("unexpected signature %q", before)
	}

	os.WriteFile(filepath.Join(folder, "prefs"), []byte("changed"), 0600)
	if installSignature(folder, apps) != before {
		t.Fatal("signature follows files Spotify rewrites while running")
	}

	os.WriteFile(filepath.Join(apps, "xpui.spa"), []byte("changed"), 0600)
	if installSignature(folder, apps) == before {
		t.Fatal("signature ignores a rewritten package")
	}
}

func TestStockPackages(t *testing.T) {
	apps := t.TempDir()
	if len(stockPackages(apps)) != 0 || len(stockPackages(filepath.Join(apps, "missing"))) != 0 {
		t.Fatal("found packages in an empty folder")
	}

	os.Mkdir(filepath.Join(apps, "xpui"), 0700)
	os.Mkdir(filepath.Join(apps, "folder.spa"), 0700)
	os.WriteFile(filepath.Join(apps, "xpui.spa"), []byte("half written"), 0600)

	packages := stockPackages(apps)
	if len(packages) != 1 || filepath.Base(packages[0]) != "xpui.spa" {
		t.Fatalf("unexpected packages %v", packages)
	}
	if validPackages(packages) {
		t.Fatal("accepted a half written package")
	}

	output, _ := os.Create(filepath.Join(apps, "xpui.spa"))
	archive := zip.NewWriter(output)
	archive.Create("index.html")
	archive.Close()
	output.Close()

	if !validPackages(packages) {
		t.Fatal("rejected a complete package")
	}
}
