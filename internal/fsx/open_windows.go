package fsx

import (
	"os"

	"golang.org/x/sys/windows"
)

// OpenRead opens a file for reading without getting in other programs'
// way: unlike os.Open it also shares delete access, so the file can be
// renamed or deleted while fdsync reads it (a scan hashing it, say).
func OpenRead(p string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return os.Open(p)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if err == windows.ERROR_FILENAME_EXCED_RANGE || err == windows.ERROR_PATH_NOT_FOUND {
			return os.Open(p) // os handles long paths (\\?\ prefix)
		}
		return nil, &os.PathError{Op: "open", Path: p, Err: err}
	}
	return os.NewFile(uintptr(h), p), nil
}
