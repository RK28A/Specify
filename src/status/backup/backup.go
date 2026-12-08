package backupstatus

import (
	"bytes"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type status struct {
	state int
}

// Status .
type Status interface {
	IsBackuped() bool
	IsEmpty() bool
	IsOutdated() bool
}

const (
	// EMPTY No backup found
	EMPTY int = iota
	// BACKUPED There is available backup
	BACKUPED
	// OUTDATED Available backup differs from the app packages Spotify currently ships
	OUTDATED
)

// Get returns status of backup folder
func Get(appsPath, backupPath string) Status {
	fileList, err := os.ReadDir(backupPath)
	if err != nil {
		log.Fatal(err)
	}

	if len(packages(fileList)) == 0 {
		return status{
			state: EMPTY}
	}

	appList, _ := os.ReadDir(appsPath)
	for _, name := range packages(appList) {
		if !sameContent(filepath.Join(appsPath, name), filepath.Join(backupPath, name)) {
			return status{
				state: OUTDATED}
		}
	}

	return status{
		state: BACKUPED}
}

func packages(fileList []os.DirEntry) []string {
	names := []string{}
	for _, file := range fileList {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".spa") {
			names = append(names, file.Name())
		}
	}
	return names
}

func sameContent(pathA, pathB string) bool {
	infoA, err := os.Stat(pathA)
	if err != nil {
		return false
	}
	infoB, err := os.Stat(pathB)
	if err != nil {
		return false
	}
	if infoA.Size() != infoB.Size() {
		return false
	}

	fileA, err := os.Open(pathA)
	if err != nil {
		return false
	}
	defer fileA.Close()
	fileB, err := os.Open(pathB)
	if err != nil {
		return false
	}
	defer fileB.Close()

	bufferA := make([]byte, 256*1024)
	bufferB := make([]byte, 256*1024)
	for {
		readA, errA := io.ReadFull(fileA, bufferA)
		readB, errB := io.ReadFull(fileB, bufferB)
		if readA != readB || !bytes.Equal(bufferA[:readA], bufferB[:readB]) {
			return false
		}
		if errA != nil || errB != nil {
			return isEnd(errA) && isEnd(errB)
		}
	}
}

func isEnd(err error) bool {
	return err == io.EOF || err == io.ErrUnexpectedEOF
}

func (s status) IsBackuped() bool {
	return s.state == BACKUPED
}

func (s status) IsEmpty() bool {
	return s.state == EMPTY
}

func (s status) IsOutdated() bool {
	return s.state == OUTDATED
}
