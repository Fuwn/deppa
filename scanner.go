package main

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
var errContainsWorkingDirectory = errors.New("refused: contains the current working directory")

type dependencyDirectory struct {
	path         string
	relativePath string
	sizeBytes    int64
}

type deletionFailure struct {
	path  string
	cause error
}

type deletionResult struct {
	freedBytes   int64
	deletedCount int
	failures     []deletionFailure
}

// scanForDependencies returns the dependency directories below rootPath, largest first.
func scanForDependencies(rootPath string) ([]dependencyDirectory, error) {
	var dependencies []dependencyDirectory
	walkError := filepath.WalkDir(rootPath, func(currentPath string, entry fs.DirEntry, accessError error) error {
		if accessError != nil {
			if currentPath == rootPath {
				return accessError
			}

			return filepath.SkipDir
		}

		if !entry.IsDir() || currentPath == rootPath {
			return nil
		}

		if ignoredDirectories[entry.Name()] {
			return filepath.SkipDir
		}

		if knownDependencyDirectories[entry.Name()] {
			relativePath, _ := filepath.Rel(rootPath, currentPath)

			dependencies = append(dependencies, dependencyDirectory{path: currentPath, relativePath: relativePath})

			return filepath.SkipDir
		}

		return nil
	})

	if walkError != nil {
		return nil, walkError
	}

	var sizing sync.WaitGroup
	sizingSlots := make(chan struct{}, runtime.NumCPU())

	for dependencyIndex := range dependencies {
		sizing.Go(func() {
			sizingSlots <- struct{}{}

			dependencies[dependencyIndex].sizeBytes = calculateDirectorySize(dependencies[dependencyIndex].path)

			<-sizingSlots
		})
	}

	sizing.Wait()
	slices.SortFunc(dependencies, func(first, second dependencyDirectory) int {
		return cmp.Compare(second.sizeBytes, first.sizeBytes)
	})

	return dependencies, nil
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

		totalSize += allocatedBytes(fileInformation)

		return nil
	})

	return totalSize
}

func deleteDependencies(dependencies []dependencyDirectory, workingDirectory string) deletionResult {
	var result deletionResult

	for _, dependency := range dependencies {
		if pathContains(dependency.path, workingDirectory) {
			result.failures = append(result.failures, deletionFailure{dependency.path, errContainsWorkingDirectory})

			continue
		}

		if removeError := os.RemoveAll(dependency.path); removeError != nil {
			result.failures = append(result.failures, deletionFailure{dependency.path, removeError})

			continue
		}

		result.freedBytes += dependency.sizeBytes
		result.deletedCount++
	}

	return result
}

func pathContains(outerPath, innerPath string) bool {
	relativePath, relativeError := filepath.Rel(outerPath, innerPath)

	if relativeError != nil {
		return false
	}

	return relativePath == "." ||
		(relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(filepath.Separator)))
}
