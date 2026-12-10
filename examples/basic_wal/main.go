package main

import (
	"fmt"
	"log"
	"os"

	"github.com/resplix/wal-go/wal"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./examples/basic_wal WAL_DIRECTORY")
	}
	if err := run(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func run(dir string) error {
	writer, err := wal.Open(dir)
	if err != nil {
		return err
	}
	defer writer.Close()
	if err := writer.Replay(func(frame wal.Frame) error {
		fmt.Printf("replayed %d: %s\n", frame.SequenceID, frame.Payload)
		return nil
	}); err != nil {
		return err
	}
	id, err := writer.Append([]byte("checkpoint"))
	if err != nil {
		return err
	}
	if err := writer.Sync(); err != nil {
		return err
	}
	fmt.Printf("committed %d\n", id)
	return nil
}
