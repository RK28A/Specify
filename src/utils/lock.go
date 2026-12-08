package utils

import (
	"errors"
	"os"
	"time"
)

var ErrLocked = errors.New("locked by another process")

type FileLock struct {
	file *os.File
}

func TryLock(path string) (*FileLock, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}

	if err := lockFile(file); err != nil {
		file.Close()
		return nil, err
	}

	return &FileLock{file: file}, nil
}

func WaitLock(path string, timeout time.Duration) (*FileLock, error) {
	deadline := time.Now().Add(timeout)
	for {
		lock, err := TryLock(path)
		if !errors.Is(err, ErrLocked) || !time.Now().Before(deadline) {
			return lock, err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (l *FileLock) Unlock() {
	if l == nil || l.file == nil {
		return
	}
	l.file.Close()
	l.file = nil
}
