package wal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
)

// Read returns one confirmed record using the sparse index rebuilt at open.
func (w *Writer) Read(sequence uint64) (Frame, error) {
	w.mu.Lock()
	if w.active == nil {
		w.mu.Unlock()
		return Frame{}, ErrClosed
	}
	if sequence >= w.durableSequence {
		w.mu.Unlock()
		return Frame{}, ErrNotDurable
	}
	id, offset, next := locate(w.segments, sequence)
	segment := w.segments[id]
	path := segmentPath(w.dir, uint64(id))
	limit := min(segment.size, w.durableEnd-segment.base)
	w.mu.Unlock()

	file, err := os.Open(path)
	if err != nil {
		return Frame{}, err
	}
	defer file.Close()
	if _, err := file.Seek(int64(offset), io.SeekStart); err != nil {
		return Frame{}, err
	}
	reader := bufio.NewReader(file)
	var payload []byte
	for {
		frame, err := readOrderedFrame(reader, limit-offset, next, payload)
		if err != nil {
			return Frame{}, err
		}
		if next == sequence {
			return frame, nil
		}
		payload = frame.Payload
		offset += headerLen + uint64(len(payload))
		next++
	}
}

// Replay streams a snapshot of the confirmed prefix. The callback can invoke
// Writer methods. Appends or syncs during replay leave its snapshot unchanged.
// A callback error stops replay and is returned to the caller.
func (w *Writer) Replay(visit func(Frame) error) error {
	if visit == nil {
		return errors.New("wal: nil replay callback")
	}
	w.mu.Lock()
	if w.active == nil {
		w.mu.Unlock()
		return ErrClosed
	}
	dir, remaining, count := w.dir, w.durableEnd, w.durableSequence
	lastSegment := uint64(len(w.segments) - 1)
	w.mu.Unlock()

	var next uint64
	for id := uint64(0); remaining != 0 && id <= lastSegment; id++ {
		bytes, frames, err := replaySegment(segmentPath(dir, id), remaining, count, next, visit)
		if err != nil {
			return err
		}
		remaining -= bytes
		next = frames
	}
	if remaining != 0 || next != count {
		return fmt.Errorf("%w: incomplete durable replay", ErrCorrupt)
	}
	return nil
}

func replaySegment(
	path string, remaining, count, next uint64, visit func(Frame) error,
) (uint64, uint64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, next, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, next, err
	}
	limit := min(uint64(info.Size()), remaining)
	if limit == 0 {
		return 0, next, fmt.Errorf("%w: empty segment within durable replay", ErrCorrupt)
	}
	reader := bufio.NewReader(file)
	var offset uint64
	for offset < limit {
		if next >= count {
			return 0, next, fmt.Errorf("%w: too many frames in durable prefix", ErrCorrupt)
		}
		frame, err := readOrderedFrame(reader, limit-offset, next, nil)
		if err != nil {
			return 0, next, err
		}
		offset += headerLen + uint64(len(frame.Payload))
		next++
		if err := visit(frame); err != nil {
			return 0, next, err
		}
	}
	return offset, next, nil
}

func readOrderedFrame(reader io.Reader, remaining, sequence uint64, payload []byte) (Frame, error) {
	frame, err := readFrame(reader, remaining, payload)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return Frame{}, fmt.Errorf("%w: incomplete frame at sequence %d", ErrCorrupt, sequence)
	}
	if err != nil {
		return Frame{}, err
	}
	if frame.SequenceID != sequence {
		return Frame{}, fmt.Errorf("%w: expected sequence %d, got %d", ErrCorrupt, sequence, frame.SequenceID)
	}
	return frame, nil
}
