package main

import (
	"fmt"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"path/filepath"
	"strings"
)

type applicationPhase int

const (
	phaseScanning applicationPhase = iota
	phaseBrowsing
	phaseConfirm
	phaseDeleting
	phaseDone
)

type scanCompleteMessage struct {
	dependencies []dependencyDirectory
	scanError    error
}

type applicationModel struct {
	phase            applicationPhase
	rootPath         string
	workingDirectory string
	dependencies     []dependencyDirectory
	selected         map[int]struct{}
	cursorPosition   int
	loadingSpinner   spinner.Model
	terminalWidth    int
	terminalHeight   int
	deletion         deletionResult
	scanError        error
}

var (
	accentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	sizeStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	typeStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("178"))
)

const (
	cursorColumnWidth             = 2
	checkboxColumnWidth           = 3
	sizeColumnWidth               = 9
	typeColumnWidth               = 14
	rowGapWidth                   = 3
	rowPrefixWidth                = cursorColumnWidth + checkboxColumnWidth + sizeColumnWidth + typeColumnWidth + rowGapWidth
	browsingHeaderAndFooterHeight = 5
)

func initialModel(rootPath, workingDirectory string) applicationModel {
	return applicationModel{
		phase:            phaseScanning,
		rootPath:         rootPath,
		workingDirectory: workingDirectory,
		selected:         make(map[int]struct{}),
		loadingSpinner:   spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(accentStyle)),
	}
}

func (model applicationModel) Init() tea.Cmd {
	return tea.Batch(model.loadingSpinner.Tick, startScan(model.rootPath))
}

func startScan(rootPath string) tea.Cmd {
	return func() tea.Msg {
		dependencies, scanError := scanForDependencies(rootPath)

		return scanCompleteMessage{dependencies: dependencies, scanError: scanError}
	}
}

func startDeletion(dependencies []dependencyDirectory, workingDirectory string) tea.Cmd {
	return func() tea.Msg {
		return deleteDependencies(dependencies, workingDirectory)
	}
}

func (model applicationModel) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch typedMessage := message.(type) {
	case tea.KeyMsg:
		return model.handleKeyPress(typedMessage)
	case tea.WindowSizeMsg:
		model.terminalWidth = typedMessage.Width
		model.terminalHeight = typedMessage.Height
	case spinner.TickMsg:
		// Dropping the tick stops the spinner's self-scheduling loop, so the idle phases stop redrawing.
		if !model.showsSpinner() {
			return model, nil
		}

		var spinnerCommand tea.Cmd

		model.loadingSpinner, spinnerCommand = model.loadingSpinner.Update(message)

		return model, spinnerCommand
	case scanCompleteMessage:
		model.dependencies = typedMessage.dependencies
		model.scanError = typedMessage.scanError

		if model.scanError != nil || len(model.dependencies) == 0 {
			model.phase = phaseDone

			return model, tea.Quit
		}

		model.phase = phaseBrowsing
	case deletionResult:
		model.deletion = typedMessage
		model.phase = phaseDone

		return model, tea.Quit
	}

	return model, nil
}

func (model applicationModel) handleKeyPress(keyMessage tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	// Quitting now would kill the deletion partway through and lose its report, so wait for it to finish.
	case model.phase == phaseDeleting:
		return model, nil
	case keyMessage.String() == "ctrl+c":
		return model, tea.Quit
	case model.phase == phaseConfirm:
		return model.handleConfirmKey(keyMessage)
	case model.phase == phaseBrowsing:
		return model.handleBrowseKey(keyMessage)
	}

	return model, nil
}

func (model applicationModel) handleBrowseKey(keyMessage tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch keyMessage.String() {
	case "q":
		return model, tea.Quit
	case "up", "k":
		model.cursorPosition = max(model.cursorPosition-1, 0)
	case "down", "j":
		model.cursorPosition = min(model.cursorPosition+1, len(model.dependencies)-1)
	case " ":
		if model.isSelected(model.cursorPosition) {
			delete(model.selected, model.cursorPosition)
		} else {
			model.selected[model.cursorPosition] = struct{}{}
		}
	case "a":
		if len(model.selected) == len(model.dependencies) {
			model.selected = make(map[int]struct{})
		} else {
			for dependencyIndex := range model.dependencies {
				model.selected[dependencyIndex] = struct{}{}
			}
		}
	case "enter":
		if len(model.selected) > 0 {
			model.phase = phaseConfirm
		}
	}

	return model, nil
}

func (model applicationModel) handleConfirmKey(keyMessage tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keyMessage.String() == "y" || keyMessage.String() == "Y" {
		model.phase = phaseDeleting

		return model, tea.Batch(model.loadingSpinner.Tick, startDeletion(model.selectedDependencies(), model.workingDirectory))
	}

	model.phase = phaseBrowsing

	return model, nil
}

func (model applicationModel) showsSpinner() bool {
	return model.phase == phaseScanning || model.phase == phaseDeleting
}

func (model applicationModel) isSelected(dependencyIndex int) bool {
	_, isSelected := model.selected[dependencyIndex]

	return isSelected
}

func (model applicationModel) selectedDependencies() []dependencyDirectory {
	var selectedDependencies []dependencyDirectory

	for dependencyIndex, dependency := range model.dependencies {
		if model.isSelected(dependencyIndex) {
			selectedDependencies = append(selectedDependencies, dependency)
		}
	}

	return selectedDependencies
}

func (model applicationModel) selectedSize() int64 {
	var totalSize int64

	for dependencyIndex := range model.selected {
		totalSize += model.dependencies[dependencyIndex].sizeBytes
	}

	return totalSize
}

// View renders nothing once the work is done because the alternate screen is discarded on exit; main reports the outcome instead.
func (model applicationModel) View() string {
	switch model.phase {
	case phaseScanning:
		return fmt.Sprintf("\n  %s scanning %s\n", model.loadingSpinner.View(), model.rootPath)
	case phaseBrowsing:
		return model.viewBrowsing()
	case phaseConfirm:
		return model.viewConfirm()
	case phaseDeleting:
		return fmt.Sprintf("\n  %s deleting selected directories\n", model.loadingSpinner.View())
	}

	return ""
}

func (model applicationModel) viewBrowsing() string {
	var builder strings.Builder

	builder.WriteString("\n  ")
	builder.WriteString(accentStyle.Render("deppa"))
	builder.WriteString(dimStyle.Render(fmt.Sprintf(" — %d directories found", len(model.dependencies))))
	builder.WriteString("\n\n")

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
			cursor = accentStyle.Bold(true).Render("> ")
		}

		checkbox := dimStyle.Render("[ ]")

		if model.isSelected(displayIndex) {
			checkbox = accentStyle.Render("[x]")
		}

		formattedSize := sizeStyle.Render(fmt.Sprintf("%*s", sizeColumnWidth, formatBytes(dependency.sizeBytes)))
		formattedType := typeStyle.Render(fmt.Sprintf("%-*s", typeColumnWidth, filepath.Base(dependency.path)))
		displayPath := dependency.relativePath

		if availableWidth := model.terminalWidth - rowPrefixWidth; availableWidth > 0 {
			displayPath = ansi.Truncate(displayPath, availableWidth, "…")
		}

		fmt.Fprintf(
			&builder,
			"%s%s %s %s %s\n",
			cursor, checkbox, formattedSize, formattedType, dimStyle.Render(displayPath),
		)
	}

	builder.WriteString(dimStyle.Render(fmt.Sprintf(
		"\n  space toggle • a all • enter delete %s • q quit",
		accentStyle.Render(formatBytes(model.selectedSize())),
	)))

	return builder.String()
}

func (model applicationModel) viewConfirm() string {
	directoryNoun := "directories"

	if len(model.selected) == 1 {
		directoryNoun = "directory"
	}

	return fmt.Sprintf(
		"\n  %s %d %s (%s)?\n\n  %s\n",
		accentStyle.Bold(true).Render("delete"),
		len(model.selected),
		directoryNoun,
		accentStyle.Render(formatBytes(model.selectedSize())),
		dimStyle.Render("y confirm • any other key cancel"),
	)
}

func formatBytes(bytes int64) string {
	const (
		kilobyte = 1024
		megabyte = 1024 * kilobyte
		gigabyte = 1024 * megabyte
		terabyte = 1024 * gigabyte
	)

	switch {
	case bytes >= terabyte:
		return fmt.Sprintf("%.1f TB", float64(bytes)/float64(terabyte))
	case bytes >= gigabyte:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(gigabyte))
	case bytes >= megabyte:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(megabyte))
	case bytes >= kilobyte:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(kilobyte))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
