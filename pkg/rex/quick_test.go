package rex_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zkhvan/z/pkg/rex"
)

func TestQuickTerminalIsNotAWorkspaceTarget(t *testing.T) {
	s := givenServer(t)
	panel := s.create("quick-terminal")
	service := givenDisconnectedApp(t)

	_, byName := service.ResolveSession(t.Context(), "quick-terminal")
	_, byID := service.ResolveSession(t.Context(), panel.id)
	open := service.OpenSession(t.Context(), "quick-terminal", s.dir)
	kill := service.KillSession(t.Context(), panel.id, false)

	thenError(t, byName, rex.ErrSessionNotFound.Error())
	thenError(t, byID, rex.ErrSessionNotFound.Error())
	thenError(t, open, "reserved")
	thenError(t, kill, rex.ErrSessionNotFound.Error())
	s.thenSessions("quick-terminal")
}

func TestQuickPickerWithoutAnAppCannotCreateAnOrdinarySession(t *testing.T) {
	w := givenWorkspace(t)
	service := givenDisconnectedApp(t)

	err := service.OpenQuickPicker(t.Context())

	thenError(t, err, "client target")
	w.thenSessions("work")
}

func TestQuickPickerRespectsTheCallersDeadlineWhileWaitingForThePanel(t *testing.T) {
	w := givenWorkspace(t)
	service := givenDisconnectedApp(t)
	w.acceptToggleWithoutShowingPanel()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	err := service.OpenQuickPicker(ctx)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected caller deadline, got %v", err)
	}
	w.thenSessions("work")
}

func (w *workspace) acceptToggleWithoutShowingPanel() {
	w.t.Helper()
	w.interceptRex(`
case " $* " in
    *" client.quick_terminal.toggle "*) exit 0 ;;
esac`)
}

func TestQuickPickerDoesNotTakeOverAnUnownedTerminal(t *testing.T) {
	w := givenWorkspace(t)
	panel := w.create("quick-terminal")
	service := givenDisconnectedApp(t)
	before := panel.view()

	err := service.OpenQuickPicker(t.Context())

	thenError(t, err, "owned by the originating Rex app")
	thenEqual(t, before, panel.view())
}

func TestDismissingFromAnOrdinaryShellDoesNotToggleQuickTerminal(t *testing.T) {
	w := givenWorkspace(t)
	service := givenDisconnectedApp(t)
	t.Setenv("Z_REX_QUICK_SESSION", w.id)

	err := service.DismissQuickPicker(t.Context())

	must(t, err)
	w.thenSessions("work")
}
