
# wal-go

**A segmented Write-Ahead Log for Go infrastructure and Raft-based control planes.**

`wal-go` aims to provide durable, index-addressed log storage for distributed systems and control-plane infrastructure.

It is designed for consensus metadata, cluster membership, replicated state transitions, and other control-plane operations requiring reliable log persistence.

## Motivation

Distributed control planes maintain critical state:

- Raft terms and voting information.
- Replicated log entries.
- Cluster membership changes.
- Shard assignments and leases.
- Checkpoint metadata.
- Snapshot and recovery information.

These operations require predictable persistence and recovery semantics.

`wal-go` provides a reusable storage primitive for applications that need durable append-only logs.

## Planned capabilities

### Segmented log storage
- Append-only segment files.
- Configurable segment sizes.
- Segment rotation.
- Segment metadata.
- Recovery scanning.

### Durability
- Buffered writes.
- Explicit synchronization.
- `fdatasync` support on Linux.
- CRC32C record validation.
- Crash recovery.

### Raft-oriented operations
- Term and index metadata.
- Log entry append.
- Suffix truncation.
- Prefix compaction.
- Snapshot integration.
- Recovery from persisted entries.

### Indexing
- In-memory segment metadata.
- Index-to-offset mapping.
- Binary-search lookup.
- Rebuilt indexes during recovery.

## Architecture

```text
Raft / Control Plane
         |
         v
       wal-go
         |
    +----+----+
    |         |
  Writer    Reader
    |         |
    v         v
 Segments  Recovery
    |
    v
 CRC32C + Durable Sync
```

## Log semantics

The implementation will distinguish between:

- Physical log positions.
- Raft log indexes.
- Raft terms.
- Committed entries.
- Uncommitted entries.
- Snapshot boundaries.

Raft-specific suffix truncation and prefix compaction must respect consensus semantics rather than simply treating every record as an interchangeable sequence number.

## Design principles

- Explicit durability boundaries.
- Predictable recovery.
- Append-oriented writes.
- Efficient index lookup.
- Minimal external dependencies.
- Separation of storage and consensus policy.

## Intended consumers

- Raft implementations.
- Cluster managers.
- Distributed control planes.
- Replicated metadata services.
- Infrastructure orchestration systems.

## Development status

Early development. Raft integration, snapshot behavior, concurrent access, and crash consistency require validation.

## License

Apache-2.0 OR MIT
