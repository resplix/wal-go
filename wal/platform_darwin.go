package wal

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func syncData(file *os.File) error { return syncFile(file) }

func syncFile(file *os.File) error {
	_, err := unix.FcntlInt(file.Fd(), unix.F_FULLFSYNC, 0)
	for errors.Is(err, unix.EINTR) {
		_, err = unix.FcntlInt(file.Fd(), unix.F_FULLFSYNC, 0)
	}
	return err
}
