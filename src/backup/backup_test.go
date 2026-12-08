package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func pack(t *testing.T, path string, files map[string]string) {
	t.Helper()
	output, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()

	archive := zip.NewWriter(output)
	for name, content := range files {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		entry.Write([]byte(content))
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestVersion(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"with hash", map[string]string{"index.html": "<html>", "login.js": `x={clientVersion:"1.3.12.2781.g1dd5c2566d12",y:1}`}, "1.3.12.2781.g1dd5c2566d12"},
		{"without hash", map[string]string{"login.js": `clientVersion:"1.2.3.4"`}, "1.2.3.4"},
		{"not a script", map[string]string{"login.css": `clientVersion:"1.2.3.4"`}, ""},
		{"no version", map[string]string{"login.js": `clientVersion:e.version`}, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			folder := t.TempDir()
			pack(t, filepath.Join(folder, "login.spa"), c.files)
			if got := Version(folder); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestVersionWithoutPackage(t *testing.T) {
	folder := t.TempDir()
	if got := Version(folder); got != "" {
		t.Fatalf("got %q", got)
	}

	os.WriteFile(filepath.Join(folder, "login.spa"), []byte("not a zip"), 0600)
	if got := Version(folder); got != "" {
		t.Fatalf("got %q", got)
	}
}
