package wal

import (
	"fmt"
	"math"
	"path/filepath"
)

// Append assigns a sequence and writes a frame. Call Sync before
// acknowledging that the sequence is durable.
func (w *Writer) Append(payload []byte) (uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if err := w.checkWritable(); err != nil {
		return 0, err
	}
	if uint64(len(payload)) > uint64(w.options.MaxPayloadBytes) {
		return 0, fmt.Errorf("%w: payload of %d bytes exceeds %d bytes", ErrRecordTooLarge, len(payload), w.options.MaxPayloadBytes)
	}
	size := headerLen + uint64(len(payload))
	if size > w.options.MaxSegmentBytes {
		return 0, fmt.Errorf("%w: frame of %d bytes exceeds segment limit of %d bytes", ErrRecordTooLarge, size, w.options.MaxSegmentBytes)
	}
	if w.nextSequence == math.MaxUint64 || size > math.MaxUint64-w.end() {
		return 0, ErrLogFull
	}
	tail := &w.segments[len(w.segments)-1]
	if tail.size > w.options.MaxSegmentBytes-size {
		if err := w.rotate(); err != nil {
			return 0, w.syncFailure(err)
		}
		tail = &w.segments[len(w.segments)-1]
	}

	sequence := w.nextSequence
	if err := writeFrame(w.active, sequence, payload); err != nil {
		w.poisoned = true
		return 0, err
	}
	tail.addFrame(size)
	w.nextSequence++
	return sequence, nil
}

// Sync confirms the entire pending prefix, including appends across rotations.
// An error may leave a later watermark on disk. Close and reopen before writing again.
func (w *Writer) Sync() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if err := w.checkWritable(); err != nil {
		return err
	}
	end := w.end()
	if end == w.durableEnd {
		return nil
	}
	if err := syncData(w.active); err != nil {
		return w.syncFailure(err)
	}
	if err := writeManifest(filepath.Join(w.dir, manifestName), end, true); err != nil {
		return w.syncFailure(err)
	}
	w.durableEnd = end
	w.durableSequence = w.nextSequence
	return nil
}

func (w *Writer) rotate() error {
	base := w.end()
	if err := syncData(w.active); err != nil {
		return err
	}
	successor, err := createSegment(w.dir, uint64(len(w.segments)))
	if err != nil {
		return err
	}
	previous := w.active
	w.active = successor
	w.segments = append(w.segments, segmentIndex{base: base, first: w.nextSequence})
	return previous.Close()
}

func (w *Writer) end() uint64 {
	tail := w.segments[len(w.segments)-1]
	return tail.base + tail.size
}

func (w *Writer) checkWritable() error {
	if w.active == nil {
		return ErrClosed
	}
	if w.poisoned {
		return ErrPoisoned
	}
	return nil
}

func (w *Writer) syncFailure(cause error) error {
	w.poisoned = true
	return fmt.Errorf("%w: %w", ErrDurabilityUnknown, cause)
}
