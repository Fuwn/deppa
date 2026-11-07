package main

import (
	"cmp"
	"flag"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
)

const usageExitCode = 2

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: deppa [path]")
	}

	flag.Parse()

	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(usageExitCode)
	}

	workingDirectory, workingDirectoryError := os.Getwd()

	if workingDirectoryError != nil {
		exitWithError(workingDirectoryError)
	}

	rootPath, rootPathError := filepath.Abs(cmp.Or(flag.Arg(0), workingDirectory))

	if rootPathError != nil {
		exitWithError(rootPathError)
	}

	finalModel, runError := tea.NewProgram(initialModel(rootPath, workingDirectory), tea.WithAltScreen()).Run()

	if runError != nil {
		exitWithError(runError)
	}

	model := finalModel.(applicationModel)

	switch {
	case model.scanError != nil:
		exitWithError(model.scanError)
	case model.phase != phaseDone:
		return
	case len(model.dependencies) == 0:
		fmt.Println("no dependency directories found")
	default:
		reportDeletion(model.deletion)
	}
}

func reportDeletion(deletion deletionResult) {
	if deletion.deletedCount > 0 {
		fmt.Printf("deleted %d directories, freed %s\n", deletion.deletedCount, formatBytes(deletion.freedBytes))
	}

	for _, failure := range deletion.failures {
		fmt.Fprintf(os.Stderr, "failed to delete %s: %s\n", failure.path, failure.cause)
	}

	if len(deletion.failures) > 0 {
		os.Exit(1)
	}
}

func exitWithError(cause error) {
	fmt.Fprintf(os.Stderr, "error: %s\n", cause)
	os.Exit(1)
}
