package tests

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/resplix/wal-go/wal"
)

func open(t *testing.T, dir string, options wal.Options) *wal.Writer {
	t.Helper()
	writer, err := wal.OpenWithOptions(dir, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	return writer
}

func appendRecord(t *testing.T, writer *wal.Writer, payload []byte, expected uint64) {
	t.Helper()
	id, err := writer.Append(payload)
	if err != nil || id != expected {
		t.Fatalf("append: id=%d, want=%d, err=%v", id, expected, err)
	}
}

func commit(t *testing.T, writer *wal.Writer) {
	t.Helper()
	if err := writer.Sync(); err != nil {
		t.Fatal(err)
	}
}

func replay(t *testing.T, writer *wal.Writer) []wal.Frame {
	t.Helper()
	var frames []wal.Frame
	if err := writer.Replay(func(frame wal.Frame) error {
		frames = append(frames, frame)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return frames
}

func TestRotationAndIndexAcrossRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "wal")
	options := wal.Options{MaxSegmentBytes: 1500, MaxPayloadBytes: 100}
	writer := open(t, dir, options)

	for i := range 160 {
		appendRecord(t, writer, []byte{byte(i)}, uint64(i))
	}
	if _, err := writer.Read(0); !errors.Is(err, wal.ErrNotDurable) {
		t.Fatalf("read pending: %v", err)
	}
	if frames := replay(t, writer); len(frames) != 0 {
		t.Fatal("pending records appeared in replay")
	}
	commit(t, writer)
	appendRecord(t, writer, []byte("pending"), 160)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	writer = open(t, dir, options)
	if writer.DurableEnd() != 160*21 || writer.NextSequenceID() != 161 {
		t.Fatalf("recovery: durable=%d next=%d", writer.DurableEnd(), writer.NextSequenceID())
	}
	if _, err := writer.Read(160); !errors.Is(err, wal.ErrNotDurable) {
		t.Fatalf("read recovered pending: %v", err)
	}
	for _, id := range []uint64{0, 63, 64, 70, 71, 137, 159} {
		frame, err := writer.Read(id)
		if err != nil || frame.SequenceID != id || !slices.Equal(frame.Payload, []byte{byte(id)}) {
			t.Fatalf("read %d: %#v, %v", id, frame, err)
		}
	}
	commit(t, writer)
	frames := replay(t, writer)
	if len(frames) != 161 || string(frames[160].Payload) != "pending" {
		t.Fatal("expected the recovered pending record after commit")
	}
}

func TestExclusiveLockAndConcurrentAppends(t *testing.T) {
	dir := t.TempDir()
	writer := open(t, dir, wal.DefaultOptions())
	if other, err := wal.Open(dir); !errors.Is(err, wal.ErrWriterBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("double open: %v", err)
	}

	const count = 32
	var group sync.WaitGroup
	for i := range count {
		group.Go(func() {
			if _, err := writer.Append(fmt.Appendf(nil, "%d", i)); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	commit(t, writer)
	frames := replay(t, writer)
	if len(frames) != count {
		t.Fatalf("got %d frames, want %d", len(frames), count)
	}
	for i, frame := range frames {
		if frame.SequenceID != uint64(i) {
			t.Fatalf("out of order: %#v", frame)
		}
	}
}

func TestReplayKeepsItsWatermarkWhileCallbackCommitsMore(t *testing.T) {
	writer := open(t, t.TempDir(), wal.DefaultOptions())
	appendRecord(t, writer, []byte("first"), 0)
	commit(t, writer)
	visited := 0
	if err := writer.Replay(func(frame wal.Frame) error {
		visited++
		_, err := writer.Read(frame.SequenceID)
		if err != nil {
			return err
		}
		if visited == 1 {
			if _, err := writer.Append([]byte("second")); err != nil {
				return err
			}
			return writer.Sync()
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if visited != 1 || len(replay(t, writer)) != 2 {
		t.Fatal("replay did not keep its original watermark")
	}
}
