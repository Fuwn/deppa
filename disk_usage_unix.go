//go:build unix

package main

import (
	"io/fs"
	"syscall"
)

// The st_blocks field always counts 512-byte units, whatever the filesystem's own block size.
const bytesPerStatBlock = 512

func fileDiskUsage(fileInformation fs.FileInfo) (int64, [2]uint64, bool) {
	systemInformation, isUnixStat := fileInformation.Sys().(*syscall.Stat_t)

	if !isUnixStat {
		return fileInformation.Size(), [2]uint64{}, false
	}

	return int64(systemInformation.Blocks) * bytesPerStatBlock,
		[2]uint64{uint64(systemInformation.Dev), uint64(systemInformation.Ino)},
		systemInformation.Nlink > 1
}
