package utils

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

type GithubRelease struct {
	TagName string `json:"tag_name"`
	Message string `json:"message"`
}

const (
	Repository         = "RK28A/Specify"
	UpstreamRepository = "spicetify/cli"
)

func FetchLatestTag() (string, error) {
	return fetchLatestTag(Repository)
}

func FetchLatestUpstreamTag() (string, error) {
	return fetchLatestTag(UpstreamRepository)
}

func fetchLatestTag(repository string) (string, error) {
	res, err := http.Get("https://api.github.com/repos/" + repository + "/releases/latest")
	if err != nil {
		return "", err
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}

	var release GithubRelease
	if err = json.Unmarshal(body, &release); err != nil {
		return "", err
	}

	if release.TagName == "" {
		return "", errors.New("GitHub response: " + release.Message)
	}

	return release.TagName[1:], nil
}
