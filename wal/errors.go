package wal

import (
	"errors"
	"fmt"
)

var (
	// ErrCorrupt means recovery or replay found an invalid WAL structure.
	ErrCorrupt = errors.New("wal: corrupt log")
	// ErrWriterBusy means another process or handle holds the WAL lock.
	ErrWriterBusy = errors.New("wal: writer already open")
	// ErrNotDurable means the sequence is outside the confirmed prefix.
	ErrNotDurable = errors.New("wal: sequence not durable")
	// ErrPoisoned means a prior write or sync failed. Close and reopen the WAL.
	ErrPoisoned = errors.New("wal: writer poisoned")
	// ErrClosed means the writer has been closed.
	ErrClosed = errors.New("wal: writer closed")
	// ErrRecordTooLarge means a payload or encoded frame exceeds its configured limit.
	ErrRecordTooLarge = errors.New("wal: record exceeds configured limit")
	// ErrLogFull means the sequence or byte offset space is exhausted.
	ErrLogFull = errors.New("wal: sequence or offset space exhausted")
	// ErrDurabilityUnknown means a sync or metadata publication failed.
	ErrDurabilityUnknown = errors.New("wal: durability unknown")
	// ErrUnsupported means the platform has no WAL locking or durability backend.
	ErrUnsupported = errors.New("wal: platform unsupported")
)

// WriteError reports how much of a frame was written before an I/O error.
type WriteError struct {
	BytesWritten int
	Cause        error
}

func (e *WriteError) Error() string {
	return fmt.Sprintf("wal: write failed after %d frame bytes: %v", e.BytesWritten, e.Cause)
}

func (e *WriteError) Unwrap() error { return e.Cause }
