package wal

import (
	"encoding/binary"
	"fmt"
	"os"

	"github.com/resplix/wal-go/internal/checksum"
)

const (
	manifestName    = "MANIFEST"
	manifestMagic   = 0x52534d4e
	manifestVersion = 1
	manifestLen     = 20
)

func readManifest(path string) (uint64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() || info.Size() != manifestLen {
		return 0, fmt.Errorf("%w: invalid manifest file or length", ErrCorrupt)
	}
	var data [manifestLen]byte
	if err := readExact(file, data[:]); err != nil {
		return 0, fmt.Errorf("wal: read manifest: %w", err)
	}
	if binary.LittleEndian.Uint32(data[:4]) != manifestMagic ||
		binary.LittleEndian.Uint32(data[4:8]) != manifestVersion ||
		binary.LittleEndian.Uint32(data[16:]) != checksum.Sum(data[:16]) {
		return 0, fmt.Errorf("%w: invalid manifest magic, version, or checksum", ErrCorrupt)
	}
	return binary.LittleEndian.Uint64(data[8:16]), nil
}

func writeManifest(path string, durableEnd uint64, replace bool) error {
	var data [manifestLen]byte
	binary.LittleEndian.PutUint32(data[:4], manifestMagic)
	binary.LittleEndian.PutUint32(data[4:8], manifestVersion)
	binary.LittleEndian.PutUint64(data[8:16], durableEnd)
	binary.LittleEndian.PutUint32(data[16:], checksum.Sum(data[:16]))
	return publishFile(path, data[:], replace)
}
