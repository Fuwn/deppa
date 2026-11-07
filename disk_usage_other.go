//go:build !unix

package main

import "io/fs"

func allocatedBytes(fileInformation fs.FileInfo) int64 {
	return fileInformation.Size()
}

func fileIdentity(_ fs.FileInfo) (deviceID uint64, inodeNumber uint64, isHardLinked bool) {
	return 0, 0, false
}
