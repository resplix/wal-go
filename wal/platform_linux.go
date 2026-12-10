package wal

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func syncData(file *os.File) error {
	err := unix.Fdatasync(int(file.Fd()))
	for errors.Is(err, unix.EINTR) {
		err = unix.Fdatasync(int(file.Fd()))
	}
	return err
}

func syncFile(file *os.File) error { return file.Sync() }
