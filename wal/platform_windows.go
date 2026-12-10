package wal

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func lockFile(file *os.File) error {
	var overlapped windows.Overlapped
	err := windows.LockFileEx(windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, math.MaxUint32, math.MaxUint32, &overlapped)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrWriterBusy
	}
	return err
}

func createDirectory(path string) error {
	temp, err := os.MkdirTemp(filepath.Dir(path), ".wal-dir-")
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	return movePublishedFile(temp, path, false)
}

func movePublishedFile(from, to string, replace bool) error {
	source, err := windowsPath(from)
	if err != nil {
		return err
	}
	dest, err := windowsPath(to)
	if err != nil {
		return err
	}
	flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
	if replace {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	return windows.MoveFileEx(source, dest, flags)
}

func windowsPath(path string) (*uint16, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(path, "\\\\?\\") && !strings.HasPrefix(path, "\\\\.\\") {
		if tail, unc := strings.CutPrefix(path, "\\\\"); unc {
			path = "\\\\?\\UNC\\" + tail
		} else {
			path = "\\\\?\\" + path
		}
	}
	return windows.UTF16PtrFromString(path)
}

func syncData(file *os.File) error { return syncFile(file) }
func syncFile(file *os.File) error { return file.Sync() }

// MoveFileEx publishes namespace changes with write-through on Windows.
func syncDirectory(string) error { return nil }
