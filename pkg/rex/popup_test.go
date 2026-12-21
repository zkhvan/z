package rex_test

import (
	"testing"

	"github.com/zkhvan/z/pkg/rex"
)

func TestToggleMinimizesAndRestoresTheSameProgram(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("notes")
	before := w.running(popup.ID)
	service := rex.NewService()

	must(t, service.UsePopup(t.Context(), "notes", nil))
	hidden := w.pane(popup.Label)
	must(t, service.UsePopup(t.Context(), "notes", nil))

	if !hidden.Minimized {
		t.Fatal("first toggle left the popup visible")
	}
	thenEqual(t, popup, w.pane(popup.Label))
	thenEqual(t, before, w.running(popup.ID))
}

func TestTogglingFromAnotherPaneInThePopupMinimizesTheWholeLayer(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("notes")
	second := w.split(popup.ID, "right")
	t.Setenv("REX_BLOCK", second)

	err := rex.NewService().UsePopup(t.Context(), "notes", nil)

	must(t, err)
	if !w.pane(popup.Label).Minimized {
		t.Fatal("toggle from the split pane left the popup visible")
	}
	w.thenOnlyBlocks(w.block, popup.ID, second)
}

func TestRestoringAMinimizedPopupInAnotherWindow(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("notes")
	service := rex.NewService()
	must(t, service.UsePopup(t.Context(), "notes", nil))
	dest := w.enterNewWindow()

	err := service.UsePopup(t.Context(), "notes", nil)

	must(t, err)
	restored := w.pane(popup.Label)
	thenEqual(t, dest.ID, restored.Window)
	if restored.Minimized || !restored.Focused {
		t.Fatal("restored popup should be visible and focused")
	}
	w.thenOnlyBlocks(w.block, dest.Blocks[0], popup.ID)
}

func TestMovingANestedPopupPreservesLayoutAndProcesses(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("notes")
	right := w.split(popup.ID, "right")
	bottom := w.split(right, "below")
	before := w.pane(popup.Label)
	programs := []process{w.running(popup.ID), w.running(right), w.running(bottom)}
	dest := w.enterNewWindow()

	err := rex.NewService().OpenPopup(t.Context(), "notes", nil)

	must(t, err)
	after := w.pane(popup.Label)
	thenEqual(t, dest.ID, after.Window)
	thenEqual(t, before.Layout, after.Layout)
	thenEqual(t, before.Bounds, after.Bounds)
	thenEqual(t, programs, []process{w.running(popup.ID), w.running(right), w.running(bottom)})
	w.thenOnlyBlocks(w.block, dest.Blocks[0], popup.ID, right, bottom)
}

func TestFailedMoveLeavesTheOriginalProgramInPlace(t *testing.T) {
	w := givenWorkspace(t, "--max-blocks=3")
	popup := w.givenPopup("notes")
	program := w.running(popup.ID)
	dest := w.enterNewWindow()

	err := rex.NewService().OpenPopup(t.Context(), "notes", nil)

	thenError(t, err, "limit reached")
	thenEqual(t, popup.Window, w.pane(popup.Label).Window)
	thenEqual(t, program, w.running(popup.ID))
	w.thenOnlyBlocks(w.block, dest.Blocks[0], popup.ID)
}

func TestLostActivationReplyRestoresTheOriginalPopupAfterSwaps(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("notes")
	right := w.split(popup.ID, "right")
	dest := w.enterNewWindow()
	before := w.pane(popup.Label)
	programs := []process{w.running(popup.ID), w.running(right)}
	w.loseActivationReply()

	err := rex.NewService().OpenPopup(t.Context(), "notes", nil)

	thenError(t, err, "activation reply lost")
	thenEqual(t, dest.ID, w.view().ActiveWindowID)
	thenEqual(t, before, w.pane(popup.Label))
	thenEqual(t, programs, []process{w.running(popup.ID), w.running(right)})
	w.thenOnlyBlocks(w.block, dest.Blocks[0], popup.ID, right)
}

func (w *workspace) loseActivationReply() {
	w.t.Helper()
	w.interceptRex(`
case " $* " in
    *" session.set_layer_state "*)
        "$REAL_REX" --autostart=false "$@" >/dev/null
        echo 'activation reply lost' >&2
        exit 1 ;;
esac`)
}

func TestTiledTerminalWithPopupLabelCannotBeListedOrKilled(t *testing.T) {
	w := givenWorkspace(t)
	w.run("block", "rename", "-s", w.id, w.block, "z:popup:notes")
	service := rex.NewService()

	names, listErr := service.ListPopups(t.Context())
	killErr := service.KillPopup(t.Context(), "notes")

	must(t, listErr)
	thenError(t, killErr, "floating layer")
	thenEqual(t, 0, len(names))
	w.thenOnlyBlocks(w.block)
}

func TestAmbiguousPopupKillLeavesBothProgramsRunning(t *testing.T) {
	w := givenWorkspace(t)
	popup := w.givenPopup("notes")
	w.run("block", "rename", "-s", w.id, w.block, popup.Label)

	err := rex.NewService().KillPopup(t.Context(), "notes")

	thenError(t, err, "conflicting")
	w.thenOnlyBlocks(w.block, popup.ID)
}

func TestKillPopupClosesOnlyTheNamedTerminal(t *testing.T) {
	w := givenWorkspace(t)
	w.givenPopup("notes")
	other := w.givenPopup("other")

	err := rex.NewService().KillPopup(t.Context(), "notes")

	must(t, err)
	w.thenOnlyBlocks(w.block, other.ID)
}
