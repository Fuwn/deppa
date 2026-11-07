package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"testing"
)

func browsingModel(dependencyCount int) applicationModel {
	model := initialModel("/root", "/root")

	model.phase = phaseBrowsing
	model.dependencies = make([]dependencyDirectory, dependencyCount)

	return model
}

func pressKey(model applicationModel, key tea.KeyMsg) (applicationModel, tea.Cmd) {
	updatedModel, command := model.Update(key)

	return updatedModel.(applicationModel), command
}

var (
	keyA     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}
	keySpace = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	keyCtrlC = tea.KeyMsg{Type: tea.KeyCtrlC}
)

func TestToggleAll(t *testing.T) {
	model := browsingModel(3)

	model, _ = pressKey(model, keySpace)
	model, _ = pressKey(model, keyA)

	if len(model.selected) != 3 {
		t.Fatalf("selected %d after toggling all from partial, want 3", len(model.selected))
	}

	model, _ = pressKey(model, keyA)

	if len(model.selected) != 0 {
		t.Errorf("selected %d after toggling all from full, want 0", len(model.selected))
	}
}

func TestCtrlCIsIgnoredWhileDeleting(t *testing.T) {
	model := browsingModel(1)

	model.phase = phaseDeleting

	if _, command := pressKey(model, keyCtrlC); command != nil {
		t.Error("ctrl+c produced a command while deleting")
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
