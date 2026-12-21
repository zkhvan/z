package rex_test

import (
	"errors"
	"testing"

	"github.com/zkhvan/z/pkg/rex"
)

func TestFailedSwitchKeepsTheCurrentSessionAlive(t *testing.T) {
	w := givenWorkspace(t)
	w.create("backup")
	service := givenDisconnectedApp(t)

	err := service.KillSession(t.Context(), w.id, true)

	thenError(t, err, "could not switch")
	w.thenSessions("work", "backup")
}

func TestConfirmationExpiresWhenTheOriginChanges(t *testing.T) {
	w := givenWorkspace(t)
	confirmed := w.create("previous")

	err := rex.NewService().KillSession(t.Context(), confirmed.id, true)

	thenError(t, err, "current Rex session changed")
	w.thenSessions("work", "previous")
}

func TestClosingTheInitiatingPaneDuringKillProtectsTheRemainingPanes(t *testing.T) {
	w := givenWorkspace(t)
	other := w.split(w.block, "right")
	w.closeInitiatingPaneDuringSessionLookup()

	err := rex.NewService().KillSession(t.Context(), w.id, true)

	thenError(t, err, "current Rex session changed")
	w.thenOnlyBlocks(other)
}

func (w *workspace) closeInitiatingPaneDuringSessionLookup() {
	w.t.Helper()
	w.interceptRex(`
if [ "$1" = ls ]; then
    "$REAL_REX" --autostart=false block close -s "$REX_BLOCK" "$REX_BLOCK" >/dev/null
fi`)
}

func TestStaleSessionIDNeverMatchesAnotherSessionsLabel(t *testing.T) {
	w := givenWorkspace(t)
	stale := w.create("old")
	w.run("kill", stale.id)
	w.create(stale.id)

	err := rex.NewService().KillSession(t.Context(), stale.id, false)

	if !errors.Is(err, rex.ErrSessionNotFound) {
		t.Fatalf("expected a stale ID error, got %v", err)
	}
	w.thenSessions("work", stale.id)
}

func TestKillByNameLeavesOtherWorkspacesRunning(t *testing.T) {
	w := givenWorkspace(t)
	w.create("obsolete")

	err := rex.NewService().KillSession(t.Context(), "obsolete", false)

	must(t, err)
	w.thenSessions("work")
}

func TestLastWorkspaceClosesWithoutSwitchingToQuickTerminal(t *testing.T) {
	w := givenWorkspace(t)
	w.create("quick-terminal")

	err := rex.NewService().KillSession(t.Context(), "", true)

	must(t, err)
	w.thenSessions("quick-terminal")
}

func TestKillWithoutAnOriginRequiresAnExplicitTarget(t *testing.T) {
	s := givenServer(t)
	s.create("work")

	err := rex.NewService().KillSession(t.Context(), "", false)

	thenError(t, err, "no current Rex session")
	s.thenSessions("work")
}
