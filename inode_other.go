//go:build !unix

package main

import "io/fs"

func fileIdentity(_ fs.FileInfo) (deviceID uint64, inodeNumber uint64, isHardLinked bool) {
	return 0, 0, false
}
