package benchmarks

import (
	"testing"

	"github.com/resplix/wal-go/wal"
)

func BenchmarkCommitBatch(b *testing.B) {
	writer, err := wal.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer writer.Close()

	payload := make([]byte, 256)
	for b.Loop() {
		for range 32 {
			if _, err := writer.Append(payload); err != nil {
				b.Fatal(err)
			}
		}
		if err := writer.Sync(); err != nil {
			b.Fatal(err)
		}
	}
}
