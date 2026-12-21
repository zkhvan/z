package rex_test

import (
	"encoding/json"
	"testing"

	"github.com/zkhvan/z/pkg/rex"
)

func TestPickerShowsLocalThenConnectedWorkspacesWithoutDuplicates(t *testing.T) {
	w := givenWorkspace(t)
	w.requirePrivateHome()
	other := w.create("local")
	w.create("quick-terminal")
	remote := rex.Session{ID: "session:remote", Label: "remote"}
	t.Setenv("Z_REX_ORIGIN_SESSION", "session:origin")
	givenConnected(t, map[string][]rex.Session{
		"dev":    {remote, {ID: "session:origin", Label: "origin"}, {ID: other.id, Label: "alias"}},
		"mirror": {remote},
	})

	var choices []string
	err := rex.NewService().PickerSessions(t.Context(), func(host string, sessions []rex.Session) bool {
		for _, session := range sessions {
			choices = append(choices, host+"/"+session.Label)
		}
		return true
	})

	must(t, err)
	thenEqual(t, []string{"/local", "dev/remote"}, choices)
}

func TestInvalidConnectedSnapshotKeepsLocalChoicesAndDiscardsPartialResults(t *testing.T) {
	w := givenWorkspace(t)
	w.requirePrivateHome()
	local := w.create("local")
	t.Setenv("Z_REX_CONNECTED_SESSIONS", `{"dev":[{"session_id":"session:remote","label":"remote"}],"bad":1}`)

	var choices []rex.Session
	err := rex.NewService().PickerSessions(t.Context(), func(_ string, sessions []rex.Session) bool {
		choices = append(choices, sessions...)
		return true
	})

	must(t, err)
	thenEqual(t, []rex.Session{{ID: local.id, Label: "local"}}, choices)
}

func TestPickerStopsWhenTheConsumerHasChosenALocalSession(t *testing.T) {
	w := givenWorkspace(t)
	w.create("local")
	t.Setenv("Z_REX_CONNECTED_SESSIONS", "not valid JSON")

	var batches []string
	err := rex.NewService().PickerSessions(t.Context(), func(host string, _ []rex.Session) bool {
		batches = append(batches, host)
		return false
	})

	must(t, err)
	thenEqual(t, []string{""}, batches)
}

func TestRemoteSelectionRequiresAnIdentifiableOrigin(t *testing.T) {
	w := givenWorkspace(t)
	service := givenDisconnectedApp(t)

	err := service.SwitchRemote(t.Context(), "dev", w.id)

	thenError(t, err, "labeled Rex app")
}

func (s *server) requirePrivateHome() {
	s.t.Helper()
	var list struct {
		Home  struct{ Endpoint string }
		Hosts []json.RawMessage
	}
	s.read(&list, "hosts", "--json")
	thenEqual(s.t, "unix://"+s.dir+"/rex/server.sock", list.Home.Endpoint)
	thenEqual(s.t, 0, len(list.Hosts))
}

func givenConnected(t *testing.T, hosts map[string][]rex.Session) {
	t.Helper()
	data, err := json.Marshal(hosts)
	must(t, err)
	t.Setenv("Z_REX_CONNECTED_SESSIONS", string(data))
}
