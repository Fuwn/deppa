//go:build unix

package main

import (
	"io/fs"
	"syscall"
)

// The st_blocks field always counts 512-byte units, whatever the filesystem's own block size.
const bytesPerStatBlock = 512

func allocatedBytes(fileInformation fs.FileInfo) int64 {
	systemInformation, isUnixStat := fileInformation.Sys().(*syscall.Stat_t)

	if !isUnixStat {
		return fileInformation.Size()
	}

	return int64(systemInformation.Blocks) * bytesPerStatBlock
}

func fileIdentity(fileInformation fs.FileInfo) (deviceID uint64, inodeNumber uint64, isHardLinked bool) {
	systemInformation, isUnixStat := fileInformation.Sys().(*syscall.Stat_t)

	if !isUnixStat {
		return 0, 0, false
	}

	return uint64(systemInformation.Dev), uint64(systemInformation.Ino), systemInformation.Nlink > 1
}
