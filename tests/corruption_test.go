package tests

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/resplix/wal-go/wal"
)

func TestMissingManifestAndDurableCorruptionFailClosed(t *testing.T) {
	for _, mutate := range []struct {
		name   string
		change func(*testing.T, string)
	}{
		{"missing manifest", func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "MANIFEST")); err != nil {
				t.Fatal(err)
			}
		}},
		{"payload checksum", func(t *testing.T, dir string) {
			path := filepath.Join(dir, "seg-0.wal")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)-1] ^= 0xff
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"durable EOF on frame boundary", func(t *testing.T, dir string) {
			if err := os.Truncate(filepath.Join(dir, "seg-0.wal"), 21); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			dir := t.TempDir()
			writer := open(t, dir, wal.DefaultOptions())
			appendRecord(t, writer, []byte("a"), 0)
			appendRecord(t, writer, []byte("b"), 1)
			commit(t, writer)
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			mutate.change(t, dir)
			path := filepath.Join(dir, "seg-0.wal")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			reopened, err := wal.Open(dir)
			if reopened != nil {
				reopened.Close()
			}
			if !errors.Is(err, wal.ErrCorrupt) {
				t.Fatalf("expected corrupt log, got %v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("recovery modified durable data: %v", err)
			}
		})
	}
}
