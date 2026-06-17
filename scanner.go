package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var knownDependencyDirectories = map[string]bool{
	"node_modules": true,
	"target":       true,
	".next":        true,
	".nuxt":        true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	".gradle":      true,
	"Pods":         true,
	".zig-cache":   true,
	"zig-cache":    true,
	"zig-out":      true,
	"_build":       true,
	".dart_tool":   true,
}
var ignoredDirectories = map[string]bool{
	".git": true,
	".hg":  true,
	".svn": true,
}

type DependencyDirectory struct {
	Path          string
	RelativePath  string
	SizeBytes     int64
	DirectoryType string
}

func scanForDependencies(rootPath string) ([]DependencyDirectory, error) {
	var foundDirectories []DependencyDirectory

	walkError := filepath.WalkDir(rootPath, func(currentPath string, entry fs.DirEntry, accessError error) error {
		if accessError != nil {
			if currentPath == rootPath {
				return accessError
			}

			return filepath.SkipDir
		}

		if !entry.IsDir() {
			return nil
		}

		if ignoredDirectories[entry.Name()] {
			return filepath.SkipDir
		}

		if knownDependencyDirectories[entry.Name()] {
			relativePath, _ := filepath.Rel(rootPath, currentPath)
			foundDirectories = append(foundDirectories, DependencyDirectory{
				Path:          currentPath,
				RelativePath:  relativePath,
				DirectoryType: entry.Name(),
			})

			return filepath.SkipDir
		}

		return nil
	})

	if walkError != nil {
		return nil, walkError
	}

	var waitGroup sync.WaitGroup

	semaphore := make(chan struct{}, runtime.NumCPU())

	for directoryIndex := range foundDirectories {
		waitGroup.Add(1)

		go func(targetIndex int) {
			defer waitGroup.Done()

			semaphore <- struct{}{}

			defer func() { <-semaphore }()

			foundDirectories[targetIndex].SizeBytes = calculateDirectorySize(foundDirectories[targetIndex].Path)
		}(directoryIndex)
	}

	waitGroup.Wait()

	return foundDirectories, nil
}

func calculateDirectorySize(directoryPath string) int64 {
	var totalSize int64

	seenInodes := make(map[[2]uint64]bool)

	_ = filepath.WalkDir(directoryPath, func(_ string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return nil
		}

		fileInformation, informationError := entry.Info()

		if informationError != nil {
			return nil
		}

		if deviceID, inodeNumber, isHardLinked := fileIdentity(fileInformation); isHardLinked {
			inodeKey := [2]uint64{deviceID, inodeNumber}

			if seenInodes[inodeKey] {
				return nil
			}

			seenInodes[inodeKey] = true
		}

		totalSize += fileInformation.Size()

		return nil
	})

	return totalSize
}

type deletionFailure struct {
	Path  string
	Error error
}

func deleteDependencies(dependencies []DependencyDirectory, selected map[int]bool) (int64, int, []deletionFailure) {
	var freedBytes int64
	var deletedCount int
	var failures []deletionFailure

	currentDirectory, _ := os.Getwd()

	for dependencyIndex, dependency := range dependencies {
		if !selected[dependencyIndex] {
			continue
		}

		if currentDirectory != "" && pathContains(dependency.Path, currentDirectory) {
			failures = append(failures, deletionFailure{
				Path:  dependency.Path,
				Error: errors.New("refused: contains the current working directory"),
			})

			continue
		}

		removeError := os.RemoveAll(dependency.Path)

		if removeError != nil {
			failures = append(failures, deletionFailure{Path: dependency.Path, Error: removeError})

			continue
		}

		freedBytes += dependency.SizeBytes

		deletedCount++
	}

	return freedBytes, deletedCount, failures
}

func pathContains(outerPath, innerPath string) bool {
	relativePath, relativeError := filepath.Rel(outerPath, innerPath)

	if relativeError != nil {
		return false
	}

	return relativePath == "." ||
		(relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(filepath.Separator)))
}
