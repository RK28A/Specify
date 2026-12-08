package backup

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spicetify/cli/src/utils"
)

var clientVersionPattern = regexp.MustCompile(`clientVersion:"(\d+\.\d+\.\d+\.\d+(?:\.g[0-9a-f]+)?)"`)

// Start backing up Spotify Apps folder to backupPath
func Start(appPath, backupPath string) error {
	return utils.Copy(appPath, backupPath, false, []string{".spa"})
}

// Extract all SPA files from backupPath to extractPath
func Extract(backupPath, extractPath string) {
	spinner, _ := utils.Spinner.Start("Extracting backup")
	for _, app := range []string{"xpui", "login"} {
		appPath := filepath.Join(backupPath, app+".spa")
		appExtractToFolder := filepath.Join(extractPath, app)

		_, err := os.Stat(appPath)
		if err != nil {
			continue
		}

		err = utils.Unzip(appPath, appExtractToFolder)
		if err != nil {
			spinner.Fail("Failed to extract backup")
			utils.Fatal(err)
		}
	}
	spinner.Success("Extracted backup")
}

func Version(backupPath string) string {
	archive, err := zip.OpenReader(filepath.Join(backupPath, "login.spa"))
	if err != nil {
		return ""
	}
	defer archive.Close()

	for _, file := range archive.File {
		if !strings.HasSuffix(file.Name, ".js") {
			continue
		}

		reader, err := file.Open()
		if err != nil {
			continue
		}
		content, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			continue
		}

		if match := clientVersionPattern.FindSubmatch(content); match != nil {
			return string(match[1])
		}
	}

	return ""
}
