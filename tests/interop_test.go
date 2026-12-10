package tests

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/resplix/wal-go/wal"
)

func rustBinary(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("WAL_RS_INTEROP_BIN")
	if binary == "" {
		t.Skip("set WAL_RS_INTEROP_BIN to the published Rust reference harness")
	}
	return binary
}

func runRust(t *testing.T, binary, action, dir string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, binary, action, dir).CombinedOutput()
	if err != nil {
		t.Fatalf("Rust %s: %v\n%s", action, err, data)
	}
	return strings.TrimSpace(string(data))
}

func TestRustInterop(t *testing.T) {
	binary := rustBinary(t)
	options := wal.Options{MaxSegmentBytes: 32, MaxPayloadBytes: wal.MaxPayloadBytes}
	t.Run("Rust writes and Go commits the recovered prefix", func(t *testing.T) {
		dir := t.TempDir()
		runRust(t, binary, "seed", dir)
		writer := open(t, dir, options)
		frames := replay(t, writer)
		if len(frames) != 3 || !slices.Equal(frames[1].Payload, []byte{0, 255}) || writer.NextSequenceID() != 4 {
			t.Fatalf("unexpected recovered frames: %#v", frames)
		}
		appendRecord(t, writer, []byte("go-tail"), 4)
		commit(t, writer)
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		const want = "0:727573742d61\n1:00ff\n2:727573742d63\n3:70656e64696e67\n4:676f2d7461696c"
		if got := runRust(t, binary, "read", dir); got != want {
			t.Fatalf("Rust replay:\n%s", got)
		}
	})

	t.Run("Go writes and Rust appends", func(t *testing.T) {
		dir := t.TempDir()
		writer := open(t, dir, options)
		appendRecord(t, writer, []byte("go"), 0)
		appendRecord(t, writer, []byte{1, 255}, 1)
		commit(t, writer)
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		runRust(t, binary, "append", dir)
		writer = open(t, dir, options)
		frames := replay(t, writer)
		if len(frames) != 3 || string(frames[0].Payload) != "go" || !slices.Equal(frames[1].Payload, []byte{1, 255}) || string(frames[2].Payload) != "rust-tail" {
			t.Fatalf("Go replay: %#v", frames)
		}
	})
}

func TestRustInteropWriterLock(t *testing.T) {
	binary := rustBinary(t)
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	rust := exec.CommandContext(ctx, binary, "hold", dir)
	stdin, err := rust.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := rust.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	rust.Stderr = os.Stderr
	if err := rust.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stdin.Close()
		if err := rust.Wait(); err != nil {
			t.Error(err)
		}
	}()

	ready := bufio.NewScanner(stdout)
	if !ready.Scan() || ready.Text() != "ready" {
		t.Fatal("Rust writer did not acquire the lock")
	}
	writer, err := wal.Open(dir)
	if writer != nil {
		writer.Close()
	}
	if !errors.Is(err, wal.ErrWriterBusy) {
		t.Fatalf("expected Go writer to see the Rust lock, got %v", err)
	}
}
