package rex_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zkhvan/z/pkg/config"
	"github.com/zkhvan/z/pkg/rex"
)

func givenPresets(t *testing.T, yaml string) *rex.Service {
	t.Helper()
	service, err := rex.NewPopupService(givenConfig(t, yaml))
	must(t, err)
	return service
}

func givenConfig(t *testing.T, yaml string) rex.PopupConfig {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0600))
	cfg, err := config.NewWithDir(dir)
	must(t, err)
	return cfg
}

func TestPopupDimensionsRejectNaNAndAcceptBothBoundaries(t *testing.T) {
	for _, tc := range []struct {
		dimensions string
		valid      bool
	}{
		{"width: .nan", false},
		{"height: .nan", false},
		{"width: 0, height: 1", true},
		{"width: 1, height: 0", true},
	} {
		t.Run(tc.dimensions, func(t *testing.T) {
			cfg := givenConfig(t, "rex: {popups: {notes: {"+tc.dimensions+"}}}")

			_, err := rex.NewPopupService(cfg)

			if tc.valid {
				must(t, err)
			} else {
				thenError(t, err, "rex.popups.notes: dimensions")
			}
		})
	}
}

func TestLauncherShowsRunningProgramsFirstWithoutArguments(t *testing.T) {
	w := givenWorkspace(t)
	w.givenPopup("tool")
	service := givenPresets(t, `rex:
  popups:
    tool: {label: Tool, command: [editor, --private]}
    notes: {label: Notes}
`)

	got, err := service.PopupChoices(t.Context())

	must(t, err)
	thenEqual(t, []rex.PopupChoice{
		{Name: "tool", Label: "Tool", Program: "editor", Running: true},
		{Name: "notes", Label: "Notes", Program: "shell"},
	}, got)
}

func TestLauncherAdoptsAnExistingProgramWithoutMinimizingOrRestartingIt(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("tool")
	before := w.running(popup.ID)
	service := givenPresets(t, "rex: {popups: {tool: {label: Tool}}}")

	err := service.OpenPopup(t.Context(), "tool", nil)

	must(t, err)
	adopted := w.pane("Tool")
	if !adopted.Focused || adopted.Minimized {
		t.Fatal("choosing a running preset should keep it visible and focused")
	}
	thenEqual(t, before, w.running(adopted.ID))
	w.thenOnlyBlocks(w.block, popup.ID)
}

func TestLauncherUsesOriginDirectoryAndPresetBounds(t *testing.T) {
	w := givenWorkspace(t)
	origin := w.running(w.block)
	w.enterNewWindow()
	t.Setenv("Z_REX_ORIGIN_BLOCK", w.block)
	service := givenPresets(t, `rex:
  popups:
    tool: {label: Tool, command: [/bin/sleep, "60"], width: 0.5, height: 0.75}
`)

	err := service.OpenPopup(t.Context(), "tool", nil)

	must(t, err)
	popup := w.pane("Tool")
	thenEqual(t, [4]float64{0.25, 0.125, 0.5, 0.75}, popup.Bounds)
	thenEqual(t, origin.Cwd, w.running(popup.ID).Cwd)
}

func TestListIncludesMinimizedPresetsAndAdHocTerminalsInNameOrder(t *testing.T) {
	w := givenWorkspace(t)
	service := givenPresets(t, "rex: {popups: {tool: {label: Tool}}}")
	must(t, service.OpenPopup(t.Context(), "tool", []string{"/bin/sleep", "60"}))
	must(t, service.UsePopup(t.Context(), "tool", nil))
	w.givenPopup("notes")

	names, err := service.ListPopups(t.Context())

	must(t, err)
	thenEqual(t, []string{"notes", "tool"}, names)
}

func TestDuplicatePresetLabelsFailBeforeOpeningAnything(t *testing.T) {
	w := givenWorkspace(t)
	service := givenPresets(t, "rex: {popups: {a: {label: Tool}, b: {label: Tool}}}")

	err := service.OpenPopup(t.Context(), "a", nil)

	thenError(t, err, "duplicate Rex popup label")
	w.thenOnlyBlocks(w.block)
}
