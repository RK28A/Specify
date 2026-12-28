package utils

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		candidate string
		current   string
		expected  bool
	}{
		{"2.46.9", "2.46.8", true},
		{"v2.46.9", "2.46.8", true},
		{"2.47.0", "2.46.99", true},
		{"3.0.0", "2.99.99", true},
		{"2.46.10", "2.46.9", true},
		{"2.46.8", "2.46.8", false},
		{"2.46.7", "2.46.8", false},
		{"2.45.99", "2.46.0", false},
		{"2.46.9", "Dev", false},
		{"Dev", "2.46.8", false},
		{"2.46", "2.46.8", false},
		{"2.46.9.1", "2.46.8", false},
		{"2.46.x", "2.46.8", false},
		{"2.46.-1", "2.46.8", false},
		{"", "2.46.8", false},
		{"2.46.9", "", false},
	}

	for _, test := range cases {
		if actual := IsNewerVersion(test.candidate, test.current); actual != test.expected {
			t.Errorf("IsNewerVersion(%q, %q) = %v, expected %v", test.candidate, test.current, actual, test.expected)
		}
	}
}

func TestIsReleaseVersion(t *testing.T) {
	for version, expected := range map[string]bool{"2.46.8": true, "v2.46.8": true, "Dev": false, "": false, "2.46": false} {
		if actual := IsReleaseVersion(version); actual != expected {
			t.Errorf("IsReleaseVersion(%q) = %v, expected %v", version, actual, expected)
		}
	}
}

func TestFetchLatestRelease(t *testing.T) {
	response := `{"tag_name":"v2.46.9","assets":[{"name":"spicetify-2.46.9-windows-x64.zip","digest":"sha256:abc"},{"name":"other.zip","digest":null}]}`
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/repos/"+Repository+"/releases/latest" {
			t.Errorf("unexpected path %s", request.URL.Path)
		}
		writer.WriteHeader(status)
		writer.Write([]byte(response))
	}))
	defer server.Close()

	previous := githubAPI
	githubAPI = server.URL
	defer func() { githubAPI = previous }()

	release, err := FetchLatestRelease()
	if err != nil {
		t.Fatal(err)
	}
	if release.Version() != "2.46.9" {
		t.Errorf("unexpected version %q", release.Version())
	}
	if release.Digest("spicetify-2.46.9-windows-x64.zip") != "sha256:abc" {
		t.Errorf("unexpected digest %q", release.Digest("spicetify-2.46.9-windows-x64.zip"))
	}
	if release.Digest("other.zip") != "" || release.Digest("missing.zip") != "" {
		t.Error("expected no digest for assets without one")
	}

	tag, err := FetchLatestTag()
	if err != nil || tag != "2.46.9" {
		t.Errorf("FetchLatestTag() = %q, %v", tag, err)
	}

	status = http.StatusNotFound
	response = `{"message":"Not Found","status":"404"}`
	if _, err := FetchLatestRelease(); err == nil || err.Error() != "GitHub response: Not Found" {
		t.Errorf("unexpected error %v", err)
	}
	if tag, err := FetchLatestTag(); err == nil || tag != "" {
		t.Errorf("FetchLatestTag() = %q, %v", tag, err)
	}

	status = http.StatusBadGateway
	response = `<html>bad gateway</html>`
	if _, err := FetchLatestRelease(); err == nil || err.Error() != "GitHub response: 502 Bad Gateway" {
		t.Errorf("unexpected error %v", err)
	}

	status = http.StatusOK
	if _, err := FetchLatestRelease(); err == nil {
		t.Error("expected an error for a response that is not JSON")
	}

	status = http.StatusForbidden
	response = `{}`
	if _, err := FetchLatestRelease(); err == nil || err.Error() != "GitHub response: 403 Forbidden" {
		t.Errorf("unexpected error %v", err)
	}
}

func TestReleaseAssetURL(t *testing.T) {
	expected := "https://github.com/RK28A/Specify/releases/download/v2.46.9/spicetify-2.46.9-windows-x64.zip"
	if actual := ReleaseAssetURL("2.46.9", "spicetify-2.46.9-windows-x64.zip"); actual != expected {
		t.Errorf("unexpected URL %q", actual)
	}
}
