//go:build unix

package main

import (
	"io/fs"
	"syscall"
)

func fileIdentity(fileInformation fs.FileInfo) (deviceID uint64, inodeNumber uint64, isHardLinked bool) {
	systemInformation, isUnixStat := fileInformation.Sys().(*syscall.Stat_t)

	if !isUnixStat {
		return 0, 0, false
	}

	return uint64(systemInformation.Dev), uint64(systemInformation.Ino), systemInformation.Nlink > 1
}
