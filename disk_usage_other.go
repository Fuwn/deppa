//go:build !unix

package main

import "io/fs"

func fileDiskUsage(fileInformation fs.FileInfo) (int64, [2]uint64, bool) {
	return fileInformation.Size(), [2]uint64{}, false
}
