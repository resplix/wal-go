package wal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func segmentPath(dir string, id uint64) string {
	return filepath.Join(dir, fmt.Sprintf("seg-%d.wal", id))
}

func listSegments(dir string) ([]uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var ids []uint64
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "seg-") || !strings.HasSuffix(name, ".wal") {
			continue
		}
		number := strings.TrimSuffix(strings.TrimPrefix(name, "seg-"), ".wal")
		id, err := strconv.ParseUint(number, 10, 64)
		if err != nil || strconv.FormatUint(id, 10) != number || !entry.Type().IsRegular() {
			return nil, fmt.Errorf("%w: invalid segment %q", ErrCorrupt, name)
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for i, id := range ids {
		if id != uint64(i) {
			return nil, fmt.Errorf("%w: expected seg-%d.wal, found seg-%d.wal", ErrCorrupt, i, id)
		}
	}
	return ids, nil
}

func createSegment(dir string, id uint64) (*os.File, error) {
	path := segmentPath(dir, id)
	if err := publishFile(path, nil, false); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_RDWR, 0)
}

func ensureDirectory(dir string) error {
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("wal: %s is not a directory", dir)
		}
		if parent := filepath.Dir(dir); parent != dir {
			return syncDirectory(parent)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	parent := filepath.Dir(dir)
	if parent == dir {
		return err
	}
	if err := ensureDirectory(parent); err != nil {
		return err
	}
	if err := createDirectory(dir); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		info, statErr := os.Stat(dir)
		if statErr != nil {
			return statErr
		}
		if !info.IsDir() {
			return fmt.Errorf("wal: %s is not a directory", dir)
		}
	}
	return syncDirectory(parent)
}

func publishFile(path string, data []byte, replace bool) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".wal-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())

	if err := writePublishedFile(temp, data); err != nil {
		return err
	}
	if err := movePublishedFile(temp.Name(), path, replace); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func writePublishedFile(temp *os.File, data []byte) (err error) {
	defer func() {
		if closeErr := temp.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err = temp.Write(data); err != nil {
		return err
	}
	return syncFile(temp)
}

func writeFrame(file io.Writer, sequence uint64, payload []byte) error {
	header := encodeHeader(sequence, payload)
	total := 0
	for _, part := range [][]byte{header[:], payload} {
		if len(part) == 0 {
			continue
		}
		n, err := file.Write(part)
		total += n
		if err == nil && n != len(part) {
			err = io.ErrShortWrite
		}
		if err != nil {
			return &WriteError{BytesWritten: total, Cause: err}
		}
	}
	return nil
}
