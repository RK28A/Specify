package utils

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type GithubAsset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

type GithubRelease struct {
	TagName string        `json:"tag_name"`
	Message string        `json:"message"`
	Assets  []GithubAsset `json:"assets"`
}

const (
	Repository         = "RK28A/Specify"
	UpstreamRepository = "spicetify/cli"
	releaseInfoTimeout = 30 * time.Second
	releaseInfoMaxSize = 8 << 20
)

var (
	githubAPI = "https://api.github.com"
	githubWeb = "https://github.com"
)

func (r GithubRelease) Version() string {
	return strings.TrimPrefix(r.TagName, "v")
}

func (r GithubRelease) Digest(name string) string {
	for _, asset := range r.Assets {
		if asset.Name == name {
			return asset.Digest
		}
	}
	return ""
}

func ReleaseAssetURL(version, name string) string {
	return githubWeb + "/" + Repository + "/releases/download/v" + version + "/" + name
}

func FetchLatestRelease() (GithubRelease, error) {
	return fetchLatestRelease(Repository)
}

func FetchLatestTag() (string, error) {
	release, err := fetchLatestRelease(Repository)
	return release.Version(), err
}

func FetchLatestUpstreamTag() (string, error) {
	release, err := fetchLatestRelease(UpstreamRepository)
	return release.Version(), err
}

func fetchLatestRelease(repository string) (GithubRelease, error) {
	var release GithubRelease

	client := http.Client{Timeout: releaseInfoTimeout}
	res, err := client.Get(githubAPI + "/repos/" + repository + "/releases/latest")
	if err != nil {
		return release, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, releaseInfoMaxSize))
	if err != nil {
		return release, err
	}

	err = json.Unmarshal(body, &release)
	if err != nil && res.StatusCode == http.StatusOK {
		return GithubRelease{}, err
	}

	if err != nil || release.TagName == "" {
		reason := release.Message
		if reason == "" {
			reason = res.Status
		}
		return GithubRelease{}, errors.New("GitHub response: " + reason)
	}

	return release, nil
}

func IsReleaseVersion(version string) bool {
	_, ok := releaseVersion(version)
	return ok
}

func IsNewerVersion(candidate, current string) bool {
	next, ok := releaseVersion(candidate)
	if !ok {
		return false
	}
	now, ok := releaseVersion(current)
	if !ok {
		return false
	}

	for i := range next {
		if next[i] != now[i] {
			return next[i] > now[i]
		}
	}
	return false
}

func releaseVersion(version string) ([3]int, bool) {
	var parts [3]int
	fields := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(fields) != len(parts) {
		return parts, false
	}

	for i, field := range fields {
		value, err := strconv.Atoi(field)
		if err != nil || value < 0 {
			return parts, false
		}
		parts[i] = value
	}
	return parts, true
}
