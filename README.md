# wal-go

A segmented write-ahead log for Go workers and control planes. Its append,
commit, and replay protocol is compatible with
[resplix-wal-rs 0.1.0](https://github.com/resplix/wal-rs/releases/tag/v0.1.0).

## Install

```sh
go get github.com/resplix/wal-go/wal@v0.1.0
```

## Write and replay a checkpoint

```go
import "github.com/resplix/wal-go/wal"

func checkpoint() (wal.Frame, error) {
    writer, err := wal.Open("./checkpoints")
    if err != nil {
        return wal.Frame{}, err
    }
    defer writer.Close()

    sequence, err := writer.Append([]byte("source-position"))
    if err != nil {
        return wal.Frame{}, err
    }
    if err := writer.Sync(); err != nil {
        return wal.Frame{}, err
    }
    return writer.Read(sequence)
}
```

`Append` assigns a physical sequence ID. Call `Sync` before acknowledging an
append. You can commit several appends with one sync. `Close` releases the
exclusive writer lock and leaves the commit boundary where it is. On restart,
use `Replay` to stream the confirmed prefix, or `Read` for an indexed lookup.
Complete records beyond the watermark may survive recovery and become
durable on another sync.

`OpenWithOptions` accepts a segment size and payload limit. Start with
`wal.DefaultOptions()` to override one limit. Default limits are 256 MiB per
segment and 64 MiB per payload. One writer owns a WAL directory. Calls through
one writer are concurrency-safe, and a replay keeps its original watermark
while later appends and commits proceed.

## Scope and durability

This module stores opaque payloads and assigns physical sequence IDs. A
control plane can encode terms, indexes, and other metadata in its payloads.
Raft suffix truncation, prefix compaction, and snapshot installation require a
separate log integration and its own crash-recovery rules.

The writer implements the Rust frame and manifest formats, including legacy
frame decoding, global sequence validation, and fail-closed recovery for
confirmed data. Linux, macOS, and Windows have matching locking and sync
backends for local filesystems. See the [wire and recovery guide](docs/interop.md)
for format details and platform assumptions.

## Development

```sh
go test ./...
go vet ./...
cargo build --locked --manifest-path interop/Cargo.toml
WAL_RS_INTEROP_BIN="$PWD/interop/target/debug/wal-go-rust-interop" go test -race ./...
```

The Rust harness uses the published crate, and works with Go-created and
Rust-created logs. The test suite also exercises concurrent appends, torn tails,
durable corruption, publication failure, and writer exclusion.

## License

[Apache-2.0](LICENSE-APACHE) OR [MIT](LICENSE-MIT)
