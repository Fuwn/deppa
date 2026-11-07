package main

import (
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

	rootPath, pathError := resolveRootPath()

	if pathError != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", pathError)
		os.Exit(1)
	}

	finalModel, runError := tea.NewProgram(
		initialModel(rootPath),
		tea.WithAltScreen(),
	).Run()

	if runError != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", runError)
		os.Exit(1)
	}

	if model, isApplicationModel := finalModel.(applicationModel); isApplicationModel {
		if model.scanError != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", model.scanError)
			os.Exit(1)
		}

		if model.phase == phaseDone && len(model.dependencies) == 0 {
			fmt.Println("no dependency directories found")

			return
		}

		if model.deletedCount > 0 {
			fmt.Printf("deleted %d directories, freed %s\n", model.deletedCount, formatBytes(model.freedBytes))
		}

		for _, failure := range model.failures {
			fmt.Fprintf(os.Stderr, "failed to delete %s: %s\n", failure.Path, failure.Error)
		}

		if len(model.failures) > 0 {
			os.Exit(1)
		}
	}
}

func resolveRootPath() (string, error) {
	if flag.NArg() > 0 {
		return filepath.Abs(flag.Arg(0))
	}

	return os.Getwd()
}
