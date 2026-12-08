package utils

import (
	"errors"
	"testing"
	"time"
)

func TestIsNewerSpotifyBuild(t *testing.T) {
	cases := []struct {
		version string
		than    string
		want    bool
	}{
		{"1.3.13.9999.gffffffff", "1.3.12.2781.g1dd5c2566d12", true},
		{"1.3.12.2782.gaaaaaaaa", "1.3.12.2781.g1dd5c2566d12", true},
		{"1.3.12.2781.g1dd5c256", "1.3.12.2781.g1dd5c2566d12", false},
		{"1.3.12.2781.g1dd5c2566d12", "1.3.13.9999.gffffffff", false},
		{"1.10.0.1.g0", "1.9.0.1.g0", true},
		{"", "1.3.12.2781.g1dd5c2566d12", false},
		{"1.3.13.9999.gffffffff", "", false},
		{"1.3.13", "1.3.12.2781", false},
		{"1.3.x.1", "1.3.12.2781", false},
	}

	for _, c := range cases {
		if got := IsNewerSpotifyBuild(c.version, c.than); got != c.want {
			t.Errorf("IsNewerSpotifyBuild(%q, %q) = %v, want %v", c.version, c.than, got, c.want)
		}
	}
}

func TestLock(t *testing.T) {
	path := t.TempDir() + "/test.lock"

	lock, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock: %v", err)
	}
	if _, err := WaitLock(path, 300*time.Millisecond); !errors.Is(err, ErrLocked) {
		t.Fatalf("waiting lock: %v", err)
	}
	lock.Unlock()
	lock.Unlock()

	lock, err = WaitLock(path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	lock.Unlock()

	var missing *FileLock
	missing.Unlock()
}
