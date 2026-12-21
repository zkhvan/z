package rex_test

import (
	"path/filepath"
	"testing"

	"github.com/zkhvan/z/pkg/rex"
)

func TestSessionsIncludeTheCurrentWorkspaceInAlphabeticalOrder(t *testing.T) {
	w := givenWorkspace(t)
	w.create("quick-terminal")
	a := w.create("alpha")

	got, err := rex.NewService().Sessions(t.Context())

	must(t, err)
	thenEqual(t, []rex.Session{{ID: a.id, Label: "alpha"}, {ID: w.id, Label: "work"}}, got)
}

func TestDuplicateNamesRequireAFullID(t *testing.T) {
	w := givenWorkspace(t)
	other := w.create("work")
	service := givenDisconnectedApp(t)

	_, lookupErr := service.ResolveSession(t.Context(), "work")
	openErr := service.OpenSession(t.Context(), "work", w.dir)
	selected, err := service.ResolveSession(t.Context(), other.id)

	thenError(t, lookupErr, "multiple Rex sessions")
	thenError(t, openErr, "multiple Rex sessions")
	must(t, err)
	thenEqual(t, other.id, selected.ID)
	w.thenSessions("work", "work")
}

func TestRetryAfterFailedActivationReusesTheCreatedWorkspace(t *testing.T) {
	s := givenServer(t)
	service := givenDisconnectedApp(t)
	const name = "project/working tree"

	err := service.OpenSession(t.Context(), name, s.dir)
	thenError(t, err, "created Rex session")
	s.thenSessions(name)
	before := s.sessions()

	err = service.OpenSession(t.Context(), name, filepath.Join(s.dir, "missing"))

	thenError(t, err, "client target")
	thenEqual(t, before, s.sessions())
}

func TestMissingDirectoryDoesNotCreateAWorkspaceInHome(t *testing.T) {
	s := givenServer(t)
	service := givenDisconnectedApp(t)

	err := service.OpenSession(t.Context(), "missing", filepath.Join(s.dir, "absent"))

	thenError(t, err, "absent")
	s.thenSessions()
}

func TestNoAppMeansNoImplicitTarget(t *testing.T) {
	s := givenServer(t)

	err := rex.NewService().OpenSession(t.Context(), "project", s.dir)

	thenError(t, err, "no Rex app connected")
	s.thenSessions()
}
