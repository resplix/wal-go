package wal

import "sort"

const indexStride = 64

type segmentIndex struct {
	base    uint64
	size    uint64
	first   uint64
	count   uint64
	offsets []uint64
}

func (s *segmentIndex) addFrame(size uint64) {
	if s.count%indexStride == 0 {
		s.offsets = append(s.offsets, s.size)
	}
	s.count++
	s.size += size
}

// locate uses a sparse per-segment index. The caller guarantees that the
// requested sequence was recovered or appended by this writer.
func locate(segments []segmentIndex, sequence uint64) (int, uint64, uint64) {
	id := sort.Search(len(segments), func(i int) bool {
		return sequence < segments[i].first+segments[i].count
	})
	segment := segments[id]
	block := (sequence - segment.first) / indexStride
	return id, segment.offsets[block], segment.first + block*indexStride
}
