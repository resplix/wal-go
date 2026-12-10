//go:build !linux && !darwin && !windows

package wal

import "os"

func lockFile(*os.File) error                      { return ErrUnsupported }
func createDirectory(string) error                 { return ErrUnsupported }
func movePublishedFile(string, string, bool) error { return ErrUnsupported }
func syncData(*os.File) error                      { return ErrUnsupported }
func syncFile(*os.File) error                      { return ErrUnsupported }
func syncDirectory(string) error                   { return ErrUnsupported }
