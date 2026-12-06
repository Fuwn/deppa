package main

import (
	"cmp"
	"flag"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type applicationPhase int

const (
	phaseScanning applicationPhase = iota
	phaseBrowsing
	phaseConfirm
	phaseDeleting
	phaseDone
)
const (
	usageExitCode                 = 2
	rowPrefixWidth                = 31
	browsingHeaderAndFooterHeight = 5
	spinnerInterval               = 100 * time.Millisecond
	accentColor                   = "38;5;205"
	accentBoldColor               = "1;38;5;205"
	dimColor                      = "38;5;241"
	sizeColor                     = "38;5;39"
	typeColor                     = "38;5;178"
)

var spinnerFrames = [...]string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

type spinnerTickMessage int

type scanCompleteMessage struct {
	dependencies []dependencyDirectory
	scanError    error
}

type applicationModel struct {
	phase             applicationPhase
	rootPath          string
	workingDirectory  string
	dependencies      []dependencyDirectory
	cursorPosition    int
	spinnerFrame      int
	spinnerGeneration int
	terminalWidth     int
	terminalHeight    int
	deletion          deletionResult
	scanError         error
}

func main() {
	flag.Usage = func() { fmt.Fprintln(os.Stderr, "usage: deppa [path]") }

	flag.Parse()

	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(usageExitCode)
	}

	workingDirectory := must(os.Getwd())
	rootPath := must(filepath.Abs(cmp.Or(flag.Arg(0), workingDirectory)))
	finalModel := must(tea.NewProgram(applicationModel{rootPath: rootPath, workingDirectory: workingDirectory}, tea.WithAltScreen()).Run())
	model := finalModel.(applicationModel)

	switch {
	case model.scanError != nil:
		exitWithError(model.scanError)
	case model.phase != phaseDone:
	case len(model.dependencies) == 0:
		fmt.Println("no dependency directories found")
	default:
		if model.deletion.deletedCount > 0 {
			fmt.Printf("deleted %d directories, freed %s\n", model.deletion.deletedCount, formatBytes(model.deletion.freedBytes))
		}

		for _, failure := range model.deletion.failures {
			fmt.Fprintf(os.Stderr, "failed to delete %s: %s\n", failure.path, failure.cause)
		}

		if len(model.deletion.failures) > 0 {
			os.Exit(1)
		}
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		exitWithError(err)
	}

	return value
}

func exitWithError(cause error) {
	fmt.Fprintf(os.Stderr, "error: %s\n", cause)
	os.Exit(1)
}

func (model applicationModel) Init() tea.Cmd {
	return tea.Batch(tickSpinner(model.spinnerGeneration), func() tea.Msg {
		dependencies, scanError := scanForDependencies(model.rootPath)

		return scanCompleteMessage{dependencies: dependencies, scanError: scanError}
	})
}

func tickSpinner(generation int) tea.Cmd {
	return tea.Tick(spinnerInterval, func(time.Time) tea.Msg { return spinnerTickMessage(generation) })
}

func (model applicationModel) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch typedMessage := message.(type) {
	case tea.WindowSizeMsg:
		model.terminalWidth, model.terminalHeight = typedMessage.Width, typedMessage.Height
	case spinnerTickMessage:
		if (model.phase != phaseScanning && model.phase != phaseDeleting) || int(typedMessage) != model.spinnerGeneration {
			return model, nil
		}

		model.spinnerFrame = (model.spinnerFrame + 1) % len(spinnerFrames)

		return model, tickSpinner(model.spinnerGeneration)
	case scanCompleteMessage:
		model.dependencies, model.scanError = typedMessage.dependencies, typedMessage.scanError

		if model.scanError != nil || len(model.dependencies) == 0 {
			model.phase = phaseDone

			return model, tea.Quit
		}

		model.phase = phaseBrowsing
	case deletionResult:
		model.deletion, model.phase = typedMessage, phaseDone

		return model, tea.Quit
	case tea.KeyMsg:
		if model.phase == phaseDeleting {
			return model, nil
		}

		switch key := typedMessage.String(); {
		case key == "ctrl+c":
			return model, tea.Quit
		case model.phase == phaseConfirm:
			if key == "y" || key == "Y" {
				selected, _ := model.selectedSummary()

				model.phase = phaseDeleting
				model.spinnerGeneration++

				return model, tea.Batch(tickSpinner(model.spinnerGeneration), func() tea.Msg { return deleteDependencies(selected, model.workingDirectory) })
			}

			model.phase = phaseBrowsing
		case model.phase == phaseBrowsing:
			switch key {
			case "q":
				return model, tea.Quit
			case "up", "k":
				model.cursorPosition = max(model.cursorPosition-1, 0)
			case "down", "j":
				model.cursorPosition = min(model.cursorPosition+1, len(model.dependencies)-1)
			case " ":
				model.dependencies[model.cursorPosition].selected = !model.dependencies[model.cursorPosition].selected
			case "a":
				selected, _ := model.selectedSummary()
				selectAll := len(selected) < len(model.dependencies)

				for index := range model.dependencies {
					model.dependencies[index].selected = selectAll
				}
			case "enter":
				if selected, _ := model.selectedSummary(); len(selected) > 0 {
					model.phase = phaseConfirm
				}
			}
		}
	}

	return model, nil
}

func (model applicationModel) selectedSummary() ([]dependencyDirectory, int64) {
	var (
		selected   []dependencyDirectory
		totalBytes int64
	)

	for _, dependency := range model.dependencies {
		if dependency.selected {
			selected = append(selected, dependency)
			totalBytes += dependency.sizeBytes
		}
	}

	return selected, totalBytes
}

func (model applicationModel) View() string {
	switch model.phase {
	case phaseScanning:
		return fmt.Sprintf("\n  %s scanning %s\n", paint(accentColor, spinnerFrames[model.spinnerFrame]), model.rootPath)
	case phaseDeleting:
		return fmt.Sprintf("\n  %s deleting selected directories\n", paint(accentColor, spinnerFrames[model.spinnerFrame]))
	case phaseConfirm:
		selected, selectedBytes := model.selectedSummary()
		directoryNoun := "directories"

		if len(selected) == 1 {
			directoryNoun = "directory"
		}

		return fmt.Sprintf(
			"\n  %s %d %s (%s)?\n\n  %s\n",
			paint(accentBoldColor, "delete"),
			len(selected),
			directoryNoun,
			paint(accentColor, formatBytes(selectedBytes)),
			paint(dimColor, "y confirm • any other key cancel"),
		)
	case phaseBrowsing:
		var builder strings.Builder

		fmt.Fprintf(
			&builder,
			"\n  %s%s\n\n",
			paint(accentColor, "deppa"),
			paint(dimColor, fmt.Sprintf(" — %d directories found", len(model.dependencies))),
		)

		visibleRowCount := len(model.dependencies)

		if model.terminalHeight > 0 {
			visibleRowCount = max(model.terminalHeight-browsingHeaderAndFooterHeight, 1)
		}

		startIndex := max(model.cursorPosition-visibleRowCount+1, 0)
		endIndex := min(startIndex+visibleRowCount, len(model.dependencies))

		for displayIndex := startIndex; displayIndex < endIndex; displayIndex++ {
			dependency := model.dependencies[displayIndex]
			cursor := "  "

			if displayIndex == model.cursorPosition {
				cursor = paint(accentBoldColor, "> ")
			}

			checkbox := paint(dimColor, "[ ]")

			if dependency.selected {
				checkbox = paint(accentColor, "[x]")
			}

			displayPath := dependency.relativePath

			if availableWidth := model.terminalWidth - rowPrefixWidth; availableWidth > 0 {
				displayPath = ansi.Truncate(displayPath, availableWidth, "…")
			}

			fmt.Fprintf(
				&builder,
				"%s%s %s %s %s\n",
				cursor,
				checkbox,
				paint(sizeColor, fmt.Sprintf("%9s", formatBytes(dependency.sizeBytes))),
				paint(typeColor, fmt.Sprintf("%-14s", filepath.Base(dependency.path))),
				paint(dimColor, displayPath),
			)
		}

		_, selectedBytes := model.selectedSummary()

		fmt.Fprintf(
			&builder,
			"\n%s%s%s",
			paint(dimColor, "  space toggle • a all • enter delete "),
			paint(accentColor, formatBytes(selectedBytes)),
			paint(dimColor, " • q quit"),
		)

		return builder.String()
	}

	return ""
}

func paint(code, text string) string {
	forceColor := os.Getenv("CLICOLOR_FORCE")

	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" ||
		(os.Getenv("CLICOLOR") == "0" && (forceColor == "" || forceColor == "0")) {
		return text
	}

	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func formatBytes(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}

	value, unitIndex := float64(bytes)/1024, 0

	for value >= 1024 && unitIndex < 3 {
		value /= 1024
		unitIndex++
	}

	return fmt.Sprintf("%.1f %cB", value, "KMGT"[unitIndex])
}
