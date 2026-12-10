package wal

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/resplix/wal-go/internal/checksum"
)

func TestCurrentFrameMatchesRustGoldenBytes(t *testing.T) {
	const golden = "3250535207000000000000000300000053a7874577616c"
	payload := []byte("wal")
	var encoded bytes.Buffer
	if err := writeFrame(&encoded, 7, payload); err != nil {
		t.Fatal(err)
	}
	if actual := hex.EncodeToString(encoded.Bytes()); actual != golden {
		t.Fatalf("frame bytes %s, want %s", actual, golden)
	}
	encoded.Bytes()[4] ^= 1
	if _, err := readFrame(&encoded, uint64(encoded.Len()), nil); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("sequence corruption: %v", err)
	}
}

func TestLegacyPayloadCRC(t *testing.T) {
	payload := []byte("legacy")
	header := encodeHeader(3, payload)
	binary.LittleEndian.PutUint32(header[:4], legacyMagic)
	binary.LittleEndian.PutUint32(header[16:], checksum.Sum(payload))
	frame, err := readFrame(bytes.NewReader(append(header[:], payload...)), headerLen+uint64(len(payload)), nil)
	if err != nil || frame.SequenceID != 3 || !bytes.Equal(frame.Payload, payload) {
		t.Fatalf("legacy frame: %#v, %v", frame, err)
	}
}
