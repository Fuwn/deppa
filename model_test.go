package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"path/filepath"
	"strings"
	"testing"
)

func browsingModel(dependencyCount int) applicationModel {
	return applicationModel{
		phase:        phaseBrowsing,
		rootPath:     "/root",
		dependencies: make([]dependencyDirectory, dependencyCount),
	}
}

func pressKey(model applicationModel, key tea.KeyMsg) (applicationModel, tea.Cmd) {
	updatedModel, command := model.Update(key)

	return updatedModel.(applicationModel), command
}

var (
	keyA     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}
	keySpace = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	keyCtrlC = tea.KeyMsg{Type: tea.KeyCtrlC}
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyY     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}
	keyN     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")}
	keyQ     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}
	keyDown  = tea.KeyMsg{Type: tea.KeyDown}
	keyUp    = tea.KeyMsg{Type: tea.KeyUp}
)

func TestToggleAll(t *testing.T) {
	model := browsingModel(3)

	model, _ = pressKey(model, keySpace)
	model, _ = pressKey(model, keyA)

	if selected, _ := model.selectedSummary(); len(selected) != 3 {
		t.Fatalf("selected %d after toggling all from partial, want 3", len(selected))
	}

	model, _ = pressKey(model, keyA)

	if selected, _ := model.selectedSummary(); len(selected) != 0 {
		t.Errorf("selected %d after toggling all from full, want 0", len(selected))
	}
}

func TestCtrlCIsIgnoredWhileDeleting(t *testing.T) {
	model := browsingModel(1)

	model.phase = phaseDeleting

	if _, command := pressKey(model, keyCtrlC); command != nil {
		t.Error("ctrl+c produced a command while deleting")
	}
}

func TestSpinnerStopsTickingWhileBrowsing(t *testing.T) {
	model := browsingModel(1)

	if _, command := model.Update(spinnerTickMessage(0)); command != nil {
		t.Error("spinner scheduled another tick while browsing")
	}
}

func TestSpinnerResumesWhenDeletionStarts(t *testing.T) {
	model := browsingModel(1)

	model.dependencies[0].path = filepath.Join(t.TempDir(), "node_modules")
	model, _ = pressKey(model, keySpace)
	model, _ = pressKey(model, keyEnter)

	var command tea.Cmd

	model, command = pressKey(model, keyY)

	if _, staleCommand := model.Update(spinnerTickMessage(0)); staleCommand != nil {
		t.Error("stale spinner tick from an earlier phase rescheduled while deleting")
	}

	batch, isBatch := command().(tea.BatchMsg)

	if !isBatch {
		t.Fatal("confirming deletion did not batch its commands")
	}

	for _, batchedCommand := range batch {
		if _, isTick := batchedCommand().(spinnerTickMessage); isTick {
			return
		}
	}

	t.Error("confirming deletion did not restart the spinner")
}

func TestNavigationConfirmCancelAndQuit(t *testing.T) {
	model := browsingModel(2)

	model, _ = pressKey(model, keyDown)

	if model.cursorPosition != 1 {
		t.Fatalf("cursorPosition = %d, want 1", model.cursorPosition)
	}

	model, _ = pressKey(model, keyUp)

	if model.cursorPosition != 0 {
		t.Fatalf("cursorPosition = %d, want 0", model.cursorPosition)
	}

	model, _ = pressKey(model, keySpace)
	model, _ = pressKey(model, keyEnter)

	if model.phase != phaseConfirm {
		t.Fatalf("phase = %v, want phaseConfirm", model.phase)
	}

	model, _ = pressKey(model, keyN)

	if model.phase != phaseBrowsing {
		t.Fatalf("phase = %v, want phaseBrowsing", model.phase)
	}

	_, command := pressKey(model, keyQ)

	if command == nil || command() != tea.Quit() {
		t.Error("q did not quit from browsing")
	}
}

func TestViewBrowsingTruncatesAndScrolls(t *testing.T) {
	model := browsingModel(2)

	model.dependencies[0] = dependencyDirectory{path: "/root/project/node_modules", relativePath: "project/node_modules", sizeBytes: 2048}
	model.dependencies[1] = dependencyDirectory{path: "/root/プロジェクト/target", relativePath: "プロジェクト/target", sizeBytes: 1024}
	model.terminalWidth = 40
	model.terminalHeight = 6
	model.cursorPosition = 1

	rendered := model.View()

	if !strings.Contains(rendered, "プロジェ…") || strings.Contains(rendered, "project/") {
		t.Errorf("unexpected browsing view:\n%s", rendered)
	}
}

func TestPaintRespectsColorEnvironment(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")

	if actual := paint(accentColor, "deppa"); !strings.Contains(actual, "\x1b[") {
		t.Fatalf("paint(%q) = %q, want ANSI styling", accentColor, actual)
	}

	t.Setenv("NO_COLOR", "1")

	if actual := paint(accentColor, "deppa"); actual != "deppa" {
		t.Errorf("paint with NO_COLOR=1 = %q, want plain text", actual)
	}

	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")

	if actual := paint(accentColor, "deppa"); actual != "deppa" {
		t.Errorf("paint with TERM=dumb = %q, want plain text", actual)
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR", "0")

	if actual := paint(accentColor, "deppa"); actual != "deppa" {
		t.Errorf("paint with CLICOLOR=0 = %q, want plain text", actual)
	}

	t.Setenv("CLICOLOR_FORCE", "1")

	if actual := paint(accentColor, "deppa"); !strings.Contains(actual, "\x1b[") {
		t.Errorf("paint with CLICOLOR=0 and CLICOLOR_FORCE=1 = %q, want ANSI styling", actual)
	}
}

func TestFormatBytes(t *testing.T) {
	testCases := map[int64]string{
		0:       "0 B",
		1023:    "1023 B",
		1024:    "1.0 KB",
		1 << 20: "1.0 MB",
		1 << 30: "1.0 GB",
		1 << 40: "1.0 TB",
		1 << 50: "1024.0 TB",
	}

	for bytes, expected := range testCases {
		if actual := formatBytes(bytes); actual != expected {
			t.Errorf("formatBytes(%d) = %q, want %q", bytes, actual, expected)
		}
	}
}
