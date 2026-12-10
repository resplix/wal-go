# Rust and Go WAL interoperability

This module implements the wire format published by
[resplix-wal-rs 0.1.0](https://github.com/resplix/wal-rs/blob/v0.1.0/docs/recovery-model.md).
It shares the segment names, lock name, record sequence, and durable watermark
with that version. Close one implementation before opening the directory in
the other. The exclusive writer lock also prevents the other implementation
from opening a live directory on a supported local filesystem.

## Frame format

The 20-byte header consists of 4 bytes of magic, 8 bytes of sequence ID, 4 bytes
of payload length, and 4 bytes of CRC32C. Each field uses little-endian encoding.
The current magic is `0x52535032` and the CRC covers the sequence, length, and
payload. The legacy magic `0x52535058` uses the payload-only CRC.

For sequence 7 and payload `wal`, the current frame is:

```text
32 50 53 52 07 00 00 00 00 00 00 00 03 00 00 00 53 a7 87 45 77 61 6c
```

## Commit and recovery

Segments start at `seg-0.wal` and must be consecutively numbered. One
directory-wide sequence space starts at zero. `MANIFEST` contains the same
20-byte CRC-protected global byte watermark as Rust. Rotation syncs the
segment being sealed before publishing a successor. Commit syncs the active
segment, writes and syncs a temporary manifest, and publishes the new
watermark durably.

At startup, the writer scans and rebuilds the sparse index. It refuses a
missing manifest with existing data, numbering or sequence gaps, damage to
confirmed records, and corruption in a sealed segment. It repairs a torn
suffix of the active segment or retains a complete frame beyond the
watermark as pending. Readers validate CRCs and frame boundaries again.

Once a write or commit fails, close and reopen the writer. A write failure
carries the byte count and original error. A commit failure can leave a
later watermark on disk, so classify results using the recovered state
before acknowledging work.

## Filesystem assumptions

- Linux uses flock, fdatasync for segment data, and file plus directory
  sync for metadata publication.
- macOS uses flock and F_FULLFSYNC for regular files and directory fsync
  for namespace updates.
- Windows uses the same whole-file LockFileEx range as Rust and
  same-volume MoveFileEx with write-through after flushing the file.

The tests check process-visible recovery and interoperability. Power-loss
guarantees on a specific filesystem, disk controller, or network volume
require validation on that storage stack.
