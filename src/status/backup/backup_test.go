package backupstatus

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, folder, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestGet(t *testing.T) {
	cases := []struct {
		name     string
		apps     map[string]string
		backup   map[string]string
		empty    bool
		backuped bool
		outdated bool
	}{
		{"no backup", map[string]string{"xpui.spa": "new"}, nil, true, false, false},
		{"backup without packages", map[string]string{"xpui.spa": "new"}, map[string]string{"notes.txt": "x"}, true, false, false},
		{"applied", nil, map[string]string{"xpui.spa": "old"}, false, true, false},
		{"same packages", map[string]string{"xpui.spa": "old", "login.spa": "in"}, map[string]string{"xpui.spa": "old", "login.spa": "in"}, false, true, false},
		{"updated package of same size", map[string]string{"xpui.spa": "new"}, map[string]string{"xpui.spa": "old"}, false, false, true},
		{"updated package of other size", map[string]string{"xpui.spa": "newer"}, map[string]string{"xpui.spa": "old"}, false, false, true},
		{"package missing from backup", map[string]string{"xpui.spa": "old", "login.spa": "in"}, map[string]string{"xpui.spa": "old"}, false, false, true},
		{"package only in backup", map[string]string{"xpui.spa": "old"}, map[string]string{"xpui.spa": "old", "login.spa": "in"}, false, true, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			apps := t.TempDir()
			backup := t.TempDir()
			for name, content := range c.apps {
				write(t, apps, name, content)
			}
			for name, content := range c.backup {
				write(t, backup, name, content)
			}
			if err := os.Mkdir(filepath.Join(apps, "xpui"), 0700); err != nil {
				t.Fatal(err)
			}

			status := Get(apps, backup)
			if status.IsEmpty() != c.empty || status.IsBackuped() != c.backuped || status.IsOutdated() != c.outdated {
				t.Fatalf("empty=%v backuped=%v outdated=%v", status.IsEmpty(), status.IsBackuped(), status.IsOutdated())
			}
		})
	}
}

func TestGetWithoutAppsFolder(t *testing.T) {
	backup := t.TempDir()
	write(t, backup, "xpui.spa", "old")

	if !Get(filepath.Join(t.TempDir(), "missing"), backup).IsBackuped() {
		t.Fatal("expected a usable backup")
	}
}

func TestSameContentAcrossBuffers(t *testing.T) {
	folder := t.TempDir()
	large := make([]byte, 700*1024)
	for i := range large {
		large[i] = byte(i)
	}
	changed := append([]byte{}, large...)
	changed[len(changed)-1]++

	os.WriteFile(filepath.Join(folder, "a"), large, 0600)
	os.WriteFile(filepath.Join(folder, "b"), large, 0600)
	os.WriteFile(filepath.Join(folder, "c"), changed, 0600)

	if !sameContent(filepath.Join(folder, "a"), filepath.Join(folder, "b")) {
		t.Fatal("identical files reported as different")
	}
	if sameContent(filepath.Join(folder, "a"), filepath.Join(folder, "c")) {
		t.Fatal("different files reported as identical")
	}
}
