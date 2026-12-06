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

var (
	knownDependencyDirectories = []string{
		"node_modules", "target", ".next", ".nuxt", "__pycache__", ".venv", "venv",
		".gradle", "Pods", ".zig-cache", "zig-cache", "zig-out", "_build", ".dart_tool",
	}
	ignoredDirectories          = []string{".git", ".hg", ".svn"}
	errContainsWorkingDirectory = errors.New("refused: contains the current working directory")
)

type dependencyDirectory struct {
	path         string
	relativePath string
	sizeBytes    int64
	selected     bool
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

func scanForDependencies(rootPath string) ([]dependencyDirectory, error) {
	var dependencies []dependencyDirectory
	walkError := filepath.WalkDir(rootPath, func(currentPath string, entry fs.DirEntry, accessError error) error {
		switch {
		case accessError != nil && currentPath == rootPath:
			return accessError
		case accessError != nil:
			return filepath.SkipDir
		case !entry.IsDir() || currentPath == rootPath:
			return nil
		case slices.Contains(ignoredDirectories, entry.Name()):
			return filepath.SkipDir
		case slices.Contains(knownDependencyDirectories, entry.Name()):
			relativePath, _ := filepath.Rel(rootPath, currentPath)

			dependencies = append(dependencies, dependencyDirectory{path: currentPath, relativePath: relativePath})

			return filepath.SkipDir
		default:
			return nil
		}
	})

	if walkError != nil {
		return nil, walkError
	}

	var sizing sync.WaitGroup
	sizingSlots := make(chan struct{}, runtime.NumCPU())

	for index := range dependencies {
		sizing.Go(func() {
			sizingSlots <- struct{}{}

			dependencies[index].sizeBytes = calculateDirectorySize(dependencies[index].path)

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

		if fileInformation, informationError := entry.Info(); informationError == nil {
			bytes, inodeKey, isHardLinked := fileDiskUsage(fileInformation)

			if !isHardLinked || !seenInodes[inodeKey] {
				if isHardLinked {
					seenInodes[inodeKey] = true
				}

				totalSize += bytes
			}
		}

		return nil
	})

	return totalSize
}

func deleteDependencies(dependencies []dependencyDirectory, workingDirectory string) deletionResult {
	var result deletionResult

	for _, dependency := range dependencies {
		if pathContains(dependency.path, workingDirectory) {
			result.failures = append(result.failures, deletionFailure{dependency.path, errContainsWorkingDirectory})
		} else if removeError := os.RemoveAll(dependency.path); removeError != nil {
			result.failures = append(result.failures, deletionFailure{dependency.path, removeError})
		} else {
			result.freedBytes += dependency.sizeBytes
			result.deletedCount++
		}
	}

	return result
}

func pathContains(outerPath, innerPath string) bool {
	relativePath, relativeError := filepath.Rel(outerPath, innerPath)

	return relativeError == nil &&
		(relativePath == "." || (relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(filepath.Separator))))
}
