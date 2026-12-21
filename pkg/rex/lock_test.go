package rex_test

import (
	"context"
	"testing"
	"time"

	"github.com/zkhvan/z/pkg/rex"
)

func TestConcurrentOpenCreatesOnlyOneWorkspace(t *testing.T) {
	s := givenServer(t)
	service := givenDisconnectedApp(t)

	errs := whenConcurrent(t, 5, func(ctx context.Context) error {
		return service.OpenSession(ctx, "shared", s.dir)
	})

	for _, err := range errs {
		thenError(t, err, "client target")
	}
	s.thenSessions("shared")
}

func TestConcurrentLaunchesShareOnePopup(t *testing.T) {
	w := givenWorkspace(t)
	service := rex.NewService()

	errs := whenConcurrent(t, 4, func(ctx context.Context) error {
		return service.OpenPopup(ctx, "notes", []string{"/bin/sleep", "60"})
	})

	for _, err := range errs {
		must(t, err)
	}
	w.thenOnlyBlocks(w.block, w.pane("z:popup:notes").ID)
}

func TestConcurrentCustomCommandsEachGetANewPopup(t *testing.T) {
	w := givenWorkspace(t)
	existing := w.givenPopup("custom-1")
	service := givenPresets(t, "rex: {popups: {custom-2: {label: Reserved}}}")

	errs := whenConcurrent(t, 2, func(ctx context.Context) error {
		return service.OpenCustomPopup(ctx, []string{"/bin/sleep", "60"})
	})

	for _, err := range errs {
		must(t, err)
	}
	first, second := w.pane("z:popup:custom-3"), w.pane("z:popup:custom-4")
	if w.running(first.ID).PID == w.running(second.ID).PID {
		t.Fatal("custom commands should run in separate processes")
	}
	w.thenOnlyBlocks(w.block, existing.ID, first.ID, second.ID)
}

func whenConcurrent(t *testing.T, count int, run func(context.Context) error) []error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	results := make(chan error, count)
	for range count {
		go func() { results <- run(ctx) }()
	}
	errs := make([]error, count)
	for i := range errs {
		errs[i] = <-results
	}
	return errs
}
