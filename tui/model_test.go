package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lvim-tech/themer/internal/apply"
	"github.com/lvim-tech/themer/internal/config"
	"github.com/lvim-tech/themer/internal/theme"
)

func testModel(t *testing.T) Model {
	t.Helper()
	dir := t.TempDir()
	list := filepath.Join(dir, "themes.txt")
	if err := os.WriteFile(list, []byte("LvimEverforest_soft\nLvimNord_dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, ".theme")
	if err := os.WriteFile(state, []byte("LvimEverforest_soft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.StateFile = state
	themes, err := theme.Discover(list)
	if err != nil {
		t.Fatal(err)
	}
	m := New(cfg, themes)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return next.(Model)
}

func TestListShowsThemesAndMarksTheCurrent(t *testing.T) {
	m := testModel(t)
	view := m.View()
	for _, want := range []string{"LvimEverforest_soft", "LvimNord_dark", "●"} {
		if !strings.Contains(view, want) {
			t.Errorf("list view is missing %q", want)
		}
	}
}

// The list opens with the cursor on the active theme, not on whatever sorts
// first. The current theme here is deliberately the SECOND item: with the
// first one active the test would pass on a cursor that never moved.
func TestListOpensOnTheCurrentTheme(t *testing.T) {
	seed := testModel(t)
	if err := os.WriteFile(seed.cfg.StateFile, []byte("LvimNord_dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := New(seed.cfg, seed.themes)
	it, ok := m.list.SelectedItem().(item)
	if !ok {
		t.Fatal("nothing selected")
	}
	if it.t.Name != "LvimNord_dark" {
		t.Errorf("cursor opened on %s, not on the current theme", it.t.Name)
	}
}

// The apply screen must tell apart every outcome at a glance: the tick, the
// skip with its reason, the failure with its error.
func TestApplyScreenRendersEachStatus(t *testing.T) {
	m := testModel(t)
	m.screen = screenApply
	m.target = theme.Theme{Name: "LvimNord_dark", Family: "nord", Variant: "dark"}
	m.results = []apply.Result{
		{Index: 0, Name: "~/.theme", Status: apply.StatusOK, Note: "LvimNord_dark"},
		{Index: 1, Name: "hyprland", Status: apply.StatusSkipped, Note: "Hyprland is not running"},
		{Index: 2, Name: "kitty", Status: apply.StatusFailed, Note: "theme file missing"},
		{Index: 3, Name: "gtk 3+4", Status: apply.StatusPending},
	}
	view := m.View()
	for _, want := range []string{
		"Switching to LvimNord_dark",
		"✓", "○ ", "✗", "Hyprland is not running", "theme file missing",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("apply view is missing %q:\n%s", want, view)
		}
	}
}

// Tab narrows the list to one family and cycles back around to All;
// shift+tab walks the other way, off the first tab onto the last family.
func TestTabsCycleThroughTheFamilies(t *testing.T) {
	m := testModel(t)
	if len(m.list.Items()) != 2 {
		t.Fatalf("All should hold both themes, has %d", len(m.list.Items()))
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if n := len(m.list.Items()); n != 1 {
		t.Fatalf("the first family tab should hold 1 theme, has %d", n)
	}
	if it := m.list.Items()[0].(item); it.t.Family != "everforest" {
		t.Errorf("first tab shows %q, families out of order", it.t.Family)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	m = next.(Model)
	if m.tab != 0 {
		t.Errorf("shift+tab from the first family should return to All, tab = %d", m.tab)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	m = next.(Model)
	if m.tab != len(m.families) {
		t.Errorf("shift+tab from All should wrap to the last family, tab = %d", m.tab)
	}
	view := m.View()
	if !strings.Contains(view, "All") || !strings.Contains(view, "Nord") {
		t.Errorf("tab bar is missing its labels:\n%s", view)
	}
}

// On a terminal too narrow for the tab strip it collapses to the active tab, a
// count of the rest and the key that moves — not to a row cut off at an
// arbitrary point, which reads as though the missing families do not exist.
func TestTabStripCollapsesWhenNarrow(t *testing.T) {
	m := testModel(t)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 20, Height: 30})
	m = next.(Model)
	view := m.View()
	for _, want := range []string{"1/3", "tab moves"} {
		if !strings.Contains(view, want) {
			t.Errorf("collapsed tab strip is missing %q:\n%s", want, view)
		}
	}
	// Only the top bar collapses; the meta line still names the current theme,
	// so the family name is looked for on the strip's own row.
	if bar := strings.Split(view, "\n")[0]; strings.Contains(bar, "Everforest") {
		t.Errorf("a 20-column strip should not still name every family: %q", bar)
	}
}

// The footer is sticky: the hints sit on the bottom edge of the terminal, not
// directly under the last list row, and the frame never runs taller than the
// window.
func TestFooterSticksToTheBottomEdge(t *testing.T) {
	m := testModel(t)
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 30 {
		t.Fatalf("frame is %d lines on a 30-row terminal", len(lines))
	}
	if !strings.Contains(lines[len(lines)-1], "quit") {
		t.Errorf("the bottom row does not carry the hints: %q", lines[len(lines)-1])
	}
}

// The apply screen shares the frame: its footer sits on the bottom edge too.
func TestApplyFooterSticksToTheBottomEdge(t *testing.T) {
	m := testModel(t)
	m.screen = screenApply
	m.target = theme.Theme{Name: "LvimNord_dark", Family: "nord", Variant: "dark"}
	m.results = []apply.Result{{Index: 0, Name: "~/.theme", Status: apply.StatusOK}}
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 30 {
		t.Fatalf("apply frame is %d lines on a 30-row terminal", len(lines))
	}
	if !strings.Contains(lines[len(lines)-1], "quit") {
		t.Errorf("the bottom row does not carry the hints: %q", lines[len(lines)-1])
	}
}

// Coming back from the apply screen re-reads the state file, so the ● sits
// on the theme that was just applied, not the one the program started with.
func TestReturningFromApplyMovesTheCurrentMarker(t *testing.T) {
	m := testModel(t)
	if err := os.WriteFile(m.cfg.StateFile, []byte("LvimNord_dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.screen = screenApply
	m.applying = false
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.screen != screenList {
		t.Fatal("enter did not leave the apply screen")
	}
	if m.current != "LvimNord_dark" {
		t.Errorf("current = %q, the marker did not follow the switch", m.current)
	}
}

// manyThemesModel opens on a full 48-theme list in a short window, with the
// active theme near the END — far below the first screen of the list.
func manyThemesModel(t *testing.T, height int) Model {
	t.Helper()
	dir := t.TempDir()
	var names []string
	for _, family := range []string{"Base", "Catppuccin", "Dracula", "Everforest", "Gruvbox", "Kanagawa",
		"Material", "Nightfox", "Nord", "Rosepine", "Solarized", "Tokyonight"} {
		for _, variant := range []string{"dark", "darker", "light", "soft"} {
			names = append(names, "Lvim"+family+"_"+variant)
		}
	}
	list := filepath.Join(dir, "themes.txt")
	if err := os.WriteFile(list, []byte(strings.Join(names, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, ".theme")
	if err := os.WriteFile(state, []byte("LvimTokyonight_light\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.StateFile = state
	themes, err := theme.Discover(list)
	if err != nil {
		t.Fatal(err)
	}
	next, _ := New(cfg, themes).Update(tea.WindowSizeMsg{Width: 100, Height: height})
	return next.(Model)
}

// A current theme below the first screenful is both selected and on screen:
// the list opens on the page that holds it.
func TestListOpensScrolledToACurrentThemeBelowTheFold(t *testing.T) {
	m := manyThemesModel(t, 14)
	it, ok := m.list.SelectedItem().(item)
	if !ok || it.t.Name != "LvimTokyonight_light" {
		t.Fatalf("cursor opened on %v, not on LvimTokyonight_light", it.t.Name)
	}
	view := m.View()
	if !strings.Contains(view, "LvimTokyonight_light") {
		t.Error("the current theme is selected but not on screen")
	}
	if strings.Contains(view, "LvimBase_dark") {
		t.Error("the first page is still showing")
	}
}

// applyModel is the apply screen with more targets than the window holds.
func applyModel(t *testing.T, height, n int) Model {
	t.Helper()
	m := testModel(t)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
	m = next.(Model)
	m.screen = screenApply
	m.target = theme.Theme{Name: "LvimNord_dark", Family: "nord", Variant: "dark"}
	m.results = make([]apply.Result, n)
	for i := range m.results {
		m.results[i] = apply.Result{Index: i, Name: fmt.Sprintf("target%02d", i), Status: apply.StatusOK}
	}
	return m
}

func press(m Model, keys ...string) Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "pgdown":
			msg = tea.KeyMsg{Type: tea.KeyPgDown}
		case "end":
			msg = tea.KeyMsg{Type: tea.KeyEnd}
		case "home":
			msg = tea.KeyMsg{Type: tea.KeyHome}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

// Targets below the window are reachable: the list scrolls by line, by page
// and to either end, and the frame still fits the terminal.
func TestApplyScreenScrollsToTargetsBelowTheWindow(t *testing.T) {
	m := applyModel(t, 12, 40)
	if v := m.View(); !strings.Contains(v, "target00") || strings.Contains(v, "target39") {
		t.Fatal("the apply screen should open at the top")
	}
	m = press(m, "end")
	if v := m.View(); !strings.Contains(v, "target39") {
		t.Error("end does not reach the last target")
	}
	if n := len(strings.Split(m.View(), "\n")); n != 12 {
		t.Errorf("frame is %d lines on a 12-row terminal", n)
	}
	m = press(m, "home", "j", "j")
	if v := m.View(); strings.Contains(v, "target00") || !strings.Contains(v, "target02") {
		t.Error("j does not scroll down by one line")
	}
	m = press(m, "pgdown")
	if v := m.View(); strings.Contains(v, "target02") {
		t.Error("pgdown does not move a page")
	}
	m = press(m, "end", "down", "down")
	if v := m.View(); !strings.Contains(v, "target39") {
		t.Error("scrolling past the end lost the last target")
	}
}

// While a switch runs, the view follows the target being applied, and the
// scroll keys work — only leaving the screen waits for the switch to finish.
func TestApplyScreenFollowsTheRunningTarget(t *testing.T) {
	m := applyModel(t, 12, 40)
	m.applying = true
	for i := range m.results {
		m.results[i].Status = apply.StatusPending
	}
	next, _ := m.Update(resultMsg(apply.Result{Index: 30, Name: "target30", Status: apply.StatusRunning}))
	m = next.(Model)
	if v := m.View(); !strings.Contains(v, "target30") {
		t.Error("the running target is off screen")
	}
	m = press(m, "home")
	if v := m.View(); !strings.Contains(v, "target00") {
		t.Error("scroll keys are ignored while applying")
	}
	if m.screen != screenApply {
		t.Error("a key left the apply screen mid-switch")
	}
}

// A note wider than the window is cut, not wrapped: a wrapped row is two lines
// on screen and one in the count, and the footer is what falls off.
func TestApplyRowsNeverWrap(t *testing.T) {
	m := applyModel(t, 12, 3)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	m = next.(Model)
	m.results[1].Note = strings.Repeat("a very long note ", 10)
	for i, line := range strings.Split(m.View(), "\n") {
		if w := lipgloss.Width(line); w > 40 {
			t.Errorf("line %d is %d cells wide on a 40-column terminal", i, w)
		}
	}
}
