package tests

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/resplix/wal-go/wal"
)

func TestActiveTornTailRepairsButSealedCorruptionFails(t *testing.T) {
	dir := t.TempDir()
	options := wal.Options{MaxSegmentBytes: 21, MaxPayloadBytes: 1}
	writer := open(t, dir, options)
	appendRecord(t, writer, []byte("a"), 0)
	appendRecord(t, writer, []byte("b"), 1)
	commit(t, writer)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	appendGarbage := func(name string) {
		t.Helper()
		file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("torn")); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	appendGarbage("seg-1.wal")
	writer = open(t, dir, options)
	info, err := os.Stat(filepath.Join(dir, "seg-1.wal"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 21 || len(replay(t, writer)) != 2 {
		t.Fatal("recovery did not repair the active segment")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	appendGarbage("seg-0.wal")
	reopened, err := wal.Open(dir)
	if reopened != nil {
		reopened.Close()
	}
	if !errors.Is(err, wal.ErrCorrupt) {
		t.Fatalf("expected sealed segment corruption, got %v", err)
	}
}
