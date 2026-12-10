// Package wal implements a segmented write-ahead log compatible on disk with
// resplix-wal-rs 0.1.0.
package wal

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
)

// DefaultMaxSegmentBytes is the default maximum segment size for new appends.
const DefaultMaxSegmentBytes = 256 * 1024 * 1024

// Options controls newly appended frames. Recovery uses the protocol's hard
// payload limit so a smaller configuration can reopen an existing log.
type Options struct {
	MaxSegmentBytes uint64
	MaxPayloadBytes uint32
}

// DefaultOptions returns the Rust reference writer's default limits.
func DefaultOptions() Options {
	return Options{
		MaxSegmentBytes: DefaultMaxSegmentBytes,
		MaxPayloadBytes: MaxPayloadBytes,
	}
}

// Writer holds the exclusive WAL lock and serializes its operations.
// A Writer must be constructed with Open or OpenWithOptions and must not be copied.
type Writer struct {
	mu              sync.Mutex
	dir             string
	lock            *os.File
	active          *os.File
	segments        []segmentIndex
	options         Options
	nextSequence    uint64
	durableSequence uint64
	durableEnd      uint64
	poisoned        bool
}

// Open recovers an existing log or initializes a new one using default limits.
func Open(dir string) (*Writer, error) {
	return OpenWithOptions(dir, DefaultOptions())
}

// OpenWithOptions recovers the log and holds its exclusive lock until Close.
// A payload limit of zero allows only empty records.
func OpenWithOptions(dir string, options Options) (*Writer, error) {
	if options.MaxSegmentBytes < headerLen || options.MaxSegmentBytes > math.MaxInt64 {
		return nil, fmt.Errorf("wal: segment limit must be between %d and %d bytes", headerLen, int64(math.MaxInt64))
	}
	if options.MaxPayloadBytes > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload limit exceeds %d bytes", ErrRecordTooLarge, MaxPayloadBytes)
	}
	if dir == "" {
		return nil, errors.New("wal: directory is empty")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := ensureDirectory(dir); err != nil {
		return nil, fmt.Errorf("wal: create directory: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "LOCK"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("wal: open lock: %w", err)
	}
	if err := lockFile(lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("wal: acquire lock: %w", err)
	}
	state, err := recoverLog(dir)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &Writer{
		dir: dir, lock: lock, active: state.active, segments: state.segments, options: options,
		nextSequence: state.nextSequence, durableSequence: state.durableSequence, durableEnd: state.durableEnd,
	}, nil
}

// Close drops the writer lock. Call Sync first to confirm pending records.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.active == nil {
		return nil
	}
	err := errors.Join(w.active.Close(), w.lock.Close())
	w.active = nil
	w.lock = nil
	return err
}

// NextSequenceID returns the next sequence the writer would assign.
func (w *Writer) NextSequenceID() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.nextSequence
}

// DurableEnd returns the exclusive confirmed byte offset across all segments.
func (w *Writer) DurableEnd() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.durableEnd
}
