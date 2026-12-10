package wal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

type recoveredLog struct {
	active          *os.File
	segments        []segmentIndex
	nextSequence    uint64
	durableSequence uint64
	durableEnd      uint64
}

func recoverLog(dir string) (recoveredLog, error) {
	ids, err := listSegments(dir)
	if err != nil {
		return recoveredLog{}, err
	}
	path := filepath.Join(dir, manifestName)
	durableEnd, err := readManifest(path)
	if errors.Is(err, os.ErrNotExist) {
		if len(ids) > 0 {
			return recoveredLog{}, fmt.Errorf("%w: missing manifest for existing segments", ErrCorrupt)
		}
		if err := writeManifest(path, 0, false); err != nil {
			return recoveredLog{}, fmt.Errorf("wal: initialize manifest: %w", err)
		}
	} else if err != nil {
		return recoveredLog{}, err
	}

	state := recoveredLog{durableEnd: durableEnd}
	if len(ids) == 0 {
		if durableEnd != 0 {
			return recoveredLog{}, fmt.Errorf("%w: manifest references missing segments", ErrCorrupt)
		}
		state.active, err = createSegment(dir, 0)
		state.segments = []segmentIndex{{}}
		return state, err
	}

	var base uint64
	var payload []byte
	for i, id := range ids {
		tail := i == len(ids)-1
		file, err := os.OpenFile(segmentPath(dir, id), segmentOpenFlags(tail), 0)
		if err != nil {
			return recoveredLog{}, err
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return recoveredLog{}, err
		}
		size := uint64(info.Size())
		if size > math.MaxUint64-base {
			file.Close()
			return recoveredLog{}, ErrLogFull
		}
		segment, buffer, err := state.scanSegment(file, base, size, tail, payload)
		if err != nil {
			file.Close()
			return recoveredLog{}, err
		}
		payload = buffer
		if tail {
			if err := prepareTail(file, segment.size, size); err != nil {
				file.Close()
				return recoveredLog{}, err
			}
			state.active = file
		} else if err := file.Close(); err != nil {
			return recoveredLog{}, err
		}
		state.segments = append(state.segments, segment)
		base += segment.size
	}
	return state, nil
}

func segmentOpenFlags(tail bool) int {
	if tail {
		return os.O_RDWR
	}
	return os.O_RDONLY
}

func prepareTail(file *os.File, valid, size uint64) error {
	if valid != size {
		if err := file.Truncate(int64(valid)); err != nil {
			return err
		}
		if err := syncFile(file); err != nil {
			return err
		}
	}
	_, err := file.Seek(int64(valid), io.SeekStart)
	return err
}

func (state *recoveredLog) scanSegment(
	file *os.File, base, size uint64, tail bool, payload []byte,
) (segmentIndex, []byte, error) {
	index := segmentIndex{base: base, first: state.nextSequence}
	reader := bufio.NewReader(file)
	for index.size < size {
		offset := base + index.size
		frame, err := readFrame(reader, size-index.size, payload)
		if err != nil {
			if !errors.Is(err, ErrCorrupt) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return segmentIndex{}, nil, err
			}
			if !tail || offset < state.durableEnd {
				return segmentIndex{}, nil, fmt.Errorf("%w at byte %d: %v", ErrCorrupt, offset, err)
			}
			break
		}
		if frame.SequenceID != state.nextSequence {
			return segmentIndex{}, nil, fmt.Errorf("%w at byte %d: expected sequence %d, got %d",
				ErrCorrupt, offset, state.nextSequence, frame.SequenceID)
		}
		if state.nextSequence == math.MaxUint64 {
			return segmentIndex{}, nil, ErrLogFull
		}

		payload = frame.Payload
		index.addFrame(headerLen + uint64(len(payload)))
		state.nextSequence++
		end := base + index.size
		if offset < state.durableEnd && state.durableEnd < end {
			return segmentIndex{}, nil, fmt.Errorf("%w: durable watermark falls inside frame at byte %d", ErrCorrupt, offset)
		}
		if end <= state.durableEnd {
			state.durableSequence = state.nextSequence
		}
	}
	if (!tail && index.count == 0) || (tail && base+index.size < state.durableEnd) {
		return segmentIndex{}, nil, fmt.Errorf("%w: incomplete log at byte %d", ErrCorrupt, base+index.size)
	}
	return index, payload, nil
}
