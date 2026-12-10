package wal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/resplix/wal-go/internal/checksum"
)

const (
	frameMagic  = 0x52535032
	legacyMagic = 0x52535058
	headerLen   = 20

	// MaxPayloadBytes is the hard protocol limit, including on recovery.
	MaxPayloadBytes = 64 * 1024 * 1024
)

// Frame is a WAL record. The caller owns the returned payload.
type Frame struct {
	SequenceID uint64
	Payload    []byte
}

func encodeHeader(sequence uint64, payload []byte) [headerLen]byte {
	var header [headerLen]byte
	binary.LittleEndian.PutUint32(header[:4], frameMagic)
	binary.LittleEndian.PutUint64(header[4:12], sequence)
	binary.LittleEndian.PutUint32(header[12:16], uint32(len(payload)))
	binary.LittleEndian.PutUint32(header[16:20], checksum.Frame(header[4:16], payload))
	return header
}

// readFrame reads one record within the supplied segment-local byte limit.
func readFrame(reader io.Reader, remaining uint64, payload []byte) (Frame, error) {
	if remaining < headerLen {
		return Frame{}, io.ErrUnexpectedEOF
	}
	var header [headerLen]byte
	if err := readExact(reader, header[:]); err != nil {
		return Frame{}, err
	}
	magic := binary.LittleEndian.Uint32(header[:4])
	if magic != frameMagic && magic != legacyMagic {
		return Frame{}, fmt.Errorf("%w: unknown frame magic %#x", ErrCorrupt, magic)
	}
	size := binary.LittleEndian.Uint32(header[12:16])
	if size > MaxPayloadBytes {
		return Frame{}, fmt.Errorf("%w: payload length %d exceeds protocol limit", ErrCorrupt, size)
	}
	if uint64(size) > remaining-headerLen {
		return Frame{}, io.ErrUnexpectedEOF
	}
	if int(size) > cap(payload) {
		payload = make([]byte, size)
	} else {
		payload = payload[:size]
	}
	if err := readExact(reader, payload); err != nil {
		return Frame{}, err
	}
	sequence := binary.LittleEndian.Uint64(header[4:12])
	var crc uint32
	if magic == legacyMagic {
		crc = checksum.Sum(payload)
	} else {
		crc = checksum.Frame(header[4:16], payload)
	}
	if crc != binary.LittleEndian.Uint32(header[16:20]) {
		return Frame{}, fmt.Errorf("%w: checksum mismatch at sequence %d", ErrCorrupt, sequence)
	}
	return Frame{SequenceID: sequence, Payload: payload}, nil
}

func readExact(reader io.Reader, dst []byte) error {
	_, err := io.ReadFull(reader, dst)
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}
