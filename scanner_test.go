package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeTestFile(t *testing.T, path string, sizeBytes int) {
	t.Helper()

	if directoryError := os.MkdirAll(filepath.Dir(path), 0o755); directoryError != nil {
		t.Fatal(directoryError)
	}

	if writeError := os.WriteFile(path, make([]byte, sizeBytes), 0o644); writeError != nil {
		t.Fatal(writeError)
	}
}

func TestScanForDependencies(t *testing.T) {
	rootPath := filepath.Join(t.TempDir(), "node_modules")

	writeTestFile(t, filepath.Join(rootPath, "small", "node_modules", "file"), 10)
	writeTestFile(t, filepath.Join(rootPath, "large", "target", "file"), 100_000)
	writeTestFile(t, filepath.Join(rootPath, "large", "target", "node_modules", "nested"), 10)
	writeTestFile(t, filepath.Join(rootPath, ".git", "node_modules", "file"), 10)

	dependencies, scanError := scanForDependencies(rootPath)

	if scanError != nil {
		t.Fatal(scanError)
	}

	var relativePaths []string

	for _, dependency := range dependencies {
		relativePaths = append(relativePaths, dependency.relativePath)
	}

	expectedPaths := []string{filepath.Join("large", "target"), filepath.Join("small", "node_modules")}

	if !slices.Equal(relativePaths, expectedPaths) {
		t.Errorf("found %v, want %v (largest first, root and ignored directories skipped)", relativePaths, expectedPaths)
	}
}

func TestScanForDependenciesReportsMissingRoot(t *testing.T) {
	if _, scanError := scanForDependencies(filepath.Join(t.TempDir(), "missing")); scanError == nil {
		t.Error("expected an error for a missing root")
	}
}

func TestCalculateDirectorySizeCountsHardLinksOnce(t *testing.T) {
	singlePath := t.TempDir()
	linkedPath := t.TempDir()
	originalPath := filepath.Join(linkedPath, "original")

	writeTestFile(t, filepath.Join(singlePath, "original"), 100_000)
	writeTestFile(t, originalPath, 100_000)

	if linkError := os.Link(originalPath, filepath.Join(linkedPath, "link")); linkError != nil {
		t.Skip("hard links unsupported:", linkError)
	}

	if singleSize, linkedSize := calculateDirectorySize(singlePath), calculateDirectorySize(linkedPath); linkedSize != singleSize {
		t.Errorf("hard-linked directory measured %d bytes, want %d", linkedSize, singleSize)
	}
}

func TestDeleteDependencies(t *testing.T) {
	rootPath := t.TempDir()
	deletablePath := filepath.Join(rootPath, "node_modules")
	protectedPath := filepath.Join(rootPath, "app", "target")

	writeTestFile(t, filepath.Join(deletablePath, "file"), 10)
	writeTestFile(t, filepath.Join(protectedPath, "debug", "file"), 10)

	result := deleteDependencies([]dependencyDirectory{
		{path: deletablePath, sizeBytes: 10},
		{path: protectedPath, sizeBytes: 10},
	}, filepath.Join(protectedPath, "debug"))

	if result.deletedCount != 1 || result.freedBytes != 10 {
		t.Errorf("deleted %d freeing %d bytes, want 1 freeing 10", result.deletedCount, result.freedBytes)
	}

	if _, statError := os.Stat(deletablePath); !errors.Is(statError, os.ErrNotExist) {
		t.Errorf("%s still exists", deletablePath)
	}

	if len(result.failures) != 1 || !errors.Is(result.failures[0].cause, errContainsWorkingDirectory) {
		t.Errorf("failures = %v, want one refusal for the working directory", result.failures)
	}

	if _, statError := os.Stat(protectedPath); statError != nil {
		t.Errorf("%s was deleted despite containing the working directory", protectedPath)
	}
}

func TestPathContains(t *testing.T) {
	separator := string(filepath.Separator)
	testCases := []struct {
		outerPath, innerPath string
		expected             bool
	}{
		{separator + "a", separator + "a", true},
		{separator + "a", filepath.Join(separator, "a", "b"), true},
		{filepath.Join(separator, "a", "b"), separator + "a", false},
		{separator + "a", separator + "ab", false},
		{separator + "a", filepath.Join(separator, "..b"), false},
	}

	for _, testCase := range testCases {
		if actual := pathContains(testCase.outerPath, testCase.innerPath); actual != testCase.expected {
			t.Errorf("pathContains(%q, %q) = %v, want %v", testCase.outerPath, testCase.innerPath, actual, testCase.expected)
		}
	}
}
