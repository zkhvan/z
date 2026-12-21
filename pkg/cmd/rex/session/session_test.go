package session

import (
	"strings"
	"testing"

	"github.com/zkhvan/z/pkg/rex"
)

func TestPickerAndDismissalErrorsAreBothReported(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("REX_CLIENT", "client:app")
	t.Setenv("REX_BLOCK", "block:picker")
	t.Setenv("Z_REX_QUICK_SESSION", "session:quick")
	cmd := newUse()
	cmd.SetArgs([]string{})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true

	err := cmd.ExecuteContext(t.Context())

	if err == nil || !strings.Contains(err.Error(), "fzf") ||
		!strings.Contains(err.Error(), "check Quick Terminal focus") {
		t.Fatalf("expected both missing fzf and failed dismissal, got %v", err)
	}
}

func TestSessionChoice(t *testing.T) {
	for _, tc := range []struct{ host, label, want string }{
		{"", "notes", "notes"},
		{"dev", "notes", "notes  [dev]"},
		{"dev", "line\nother", "line other  [dev]"},
	} {
		if got := formatChoice(sessionChoice{host: tc.host, label: tc.label}, 0); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestSessionLabels(t *testing.T) {
	sessions := []rex.Session{
		{ID: "session:0000-12345678", Label: "demo"},
		{ID: "session:0000-87654321", Label: "demo"},
		{ID: "session:0000-11111111", Label: "unique"},
	}
	format := sessionLabels(sessions)
	for i, want := range []string{"demo [12345678]", "demo [87654321]", "unique"} {
		if got := format(sessions[i]); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
