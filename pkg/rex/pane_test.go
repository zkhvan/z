package rex_test

import (
	"slices"

	"github.com/zkhvan/z/pkg/rex"
)

type pane struct {
	ID, Label, Window  string
	Focused, Minimized bool
	Bounds             [4]float64
	Layout             rex.Layout
}

type process struct {
	PID int
	Cwd string
}

func (w *workspace) view() rex.View {
	w.t.Helper()
	var view rex.View
	w.read(&view, "session", "inspect", w.id, "--json")
	return view
}

func (w *workspace) pane(label string) pane {
	w.t.Helper()
	view := w.view()
	for _, win := range view.Windows {
		for _, layer := range win.Layers {
			for _, b := range layer.Blocks {
				if b.Label == label {
					return pane{
						ID: b.ID, Label: label, Window: win.ID,
						Focused:   win.ID == view.ActiveWindowID && win.FocusedBlockID == b.ID,
						Minimized: layer.State == "minimized", Bounds: layer.Bounds, Layout: layer.Layout,
					}
				}
			}
		}
	}
	w.t.Fatalf("no pane labeled %q in %s", label, w.id)
	return pane{}
}

func (w *workspace) running(id string) process {
	w.t.Helper()
	var result struct{ Child process }
	w.read(&result, "block", "call", "-s", w.id, "-b", id, "process")
	if result.Child.PID == 0 {
		w.t.Fatalf("no running child in %s", id)
	}
	return result.Child
}

func (w *workspace) thenOnlyBlocks(ids ...string) {
	w.t.Helper()
	var result struct{ Blocks []rex.Block }
	w.read(&result, "block", "ls", "-s", w.id, "--json")
	var got []string
	for _, block := range result.Blocks {
		got = append(got, block.ID)
	}
	slices.Sort(ids)
	slices.Sort(got)
	thenEqual(w.t, ids, got)
}

func (w *workspace) split(block, direction string) string {
	w.t.Helper()
	var split window
	w.read(&split, "split", "-s", w.id, "-b", block, "--split", direction, "--ratio", "35",
		"--shell=none", "--json", "--", "/bin/sleep", "60")
	return split.Blocks[0]
}

func (w *workspace) enterNewWindow() window {
	w.t.Helper()
	var win window
	w.read(&win, "window", "new", "-s", w.id, "--cwd", w.t.TempDir(),
		"--shell=none", "--json", "--", "/bin/sleep", "60")
	w.t.Setenv("REX_BLOCK", win.Blocks[0])
	return win
}

func (w *workspace) givenPopup(name string) pane {
	w.t.Helper()
	must(w.t, rex.NewService().OpenPopup(w.t.Context(), name, []string{"/bin/sleep", "60"}))
	return w.pane("z:popup:" + name)
}
