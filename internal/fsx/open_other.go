//go:build !windows

package fsx

import "os"

// OpenRead opens a file for reading (see the Windows version).
func OpenRead(p string) (*os.File, error) { return os.Open(p) }
