package wal

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type shortFrameWriter struct {
	calls int
}

func (writer *shortFrameWriter) Write(data []byte) (int, error) {
	writer.calls++
	if writer.calls == 2 {
		return 1, io.ErrClosedPipe
	}
	return len(data), nil
}

func TestWriteErrorPreservesCauseAndByteCount(t *testing.T) {
	err := writeFrame(new(shortFrameWriter), 0, []byte("payload"))
	var writeErr *WriteError
	if !errors.As(err, &writeErr) || writeErr.BytesWritten != headerLen+1 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write outcome: %v", err)
	}
}

func TestFailedManifestPublicationLeavesConfirmedPrefix(t *testing.T) {
	dir := t.TempDir()
	writer, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	if _, err := writer.Append([]byte("confirmed")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Sync(); err != nil {
		t.Fatal(err)
	}
	durable := writer.DurableEnd()
	path := filepath.Join(dir, manifestName)
	if err := os.Rename(path, filepath.Join(dir, "original-manifest")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Append([]byte("pending")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Sync(); !errors.Is(err, ErrDurabilityUnknown) {
		t.Fatalf("sync: %v", err)
	}
	if writer.DurableEnd() != durable {
		t.Fatal("failed publication advanced the watermark")
	}
	if _, err := writer.Append(nil); !errors.Is(err, ErrPoisoned) {
		t.Fatalf("append after failure: %v", err)
	}
	if _, err := writer.Read(0); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Read(1); !errors.Is(err, ErrNotDurable) {
		t.Fatalf("pending read: %v", err)
	}
}
