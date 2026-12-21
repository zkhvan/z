package rex_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/zkhvan/z/pkg/rex"
)

type server struct {
	t   *testing.T
	dir string
}

func givenServer(t *testing.T, options ...string) *server {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("Rex server tests require macOS or Linux")
	}
	if _, err := exec.LookPath("rex"); err != nil {
		t.Skip("install the Rex CLI to run the end-to-end tests")
	}

	dir := isolateRex(t)
	socket := "unix://" + filepath.Join(dir, "rex", "server.sock")
	cmd := exec.CommandContext(t.Context(), "rex", "server", "run", "--restore=false",
		"--listen", socket, "--state-dir", filepath.Join(dir, "state"))
	cmd.Args = append(cmd.Args, options...)
	cmd.Dir = dir
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	var log bytes.Buffer
	cmd.Stderr = &log
	must(t, cmd.Start())
	t.Cleanup(func() {
		if err := cmd.Wait(); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("disposable Rex server: %v\n%s", err, log.String())
		}
	})

	waitForServer(t, cmd.Process.Pid)
	return &server{t, dir}
}

func isolateRex(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "z-rex-")
	must(t, err)
	t.Cleanup(func() { must(t, os.RemoveAll(dir)) })
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "REX_") || strings.HasPrefix(key, "Z_REX_") {
			t.Setenv(key, "")
		}
	}
	for _, key := range []string{
		"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR",
	} {
		t.Setenv(key, dir)
	}
	t.Setenv("SHELL", "/bin/sh")
	must(t, os.Mkdir(filepath.Join(dir, "rex"), 0700))
	return dir
}

func waitForServer(t *testing.T, pid int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		out, err := exec.CommandContext(ctx, "rex", "--autostart=false", "whoami", "--json").Output()
		if err == nil {
			var info struct{ PID int }
			must(t, json.Unmarshal(out, &info))
			if info.PID != pid {
				t.Fatalf("refusing to test against Rex PID %d; started %d", info.PID, pid)
			}
			return
		}
		if ctx.Err() != nil {
			t.Fatalf("private Rex server did not start: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *server) interceptRex(script string) {
	s.t.Helper()
	binary, err := exec.LookPath("rex")
	must(s.t, err)
	s.t.Setenv("REAL_REX", binary)
	wrapper := "#!/bin/sh\nset -eu\n" + script + "\n" + `exec "$REAL_REX" --autostart=false "$@"`
	dir := s.t.TempDir()
	path := filepath.Join(dir, "rex")
	must(s.t, os.WriteFile(path, []byte(wrapper), 0600))
	must(s.t, os.Chmod(path, 0500))
	s.t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func (s *server) run(args ...string) []byte {
	s.t.Helper()
	cmd := exec.CommandContext(s.t.Context(), "rex", "--autostart=false")
	cmd.Args = append(cmd.Args, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		s.t.Fatalf("%s: %v: %s", cmd, err, stderr.String())
	}
	return out
}

func (s *server) read(result any, args ...string) {
	s.t.Helper()
	must(s.t, json.Unmarshal(s.run(args...), result))
}

type window struct {
	ID     string   `json:"window_id"`
	Blocks []string `json:"block_ids"`
}

type workspace struct {
	*server
	id, block string
}

func (s *server) create(name string) *workspace {
	s.t.Helper()
	var created struct {
		ID      string   `json:"session_id"`
		Windows []window `json:"initial_windows"`
	}
	s.read(&created, "new", name, "--json", "--cwd", s.dir, "--shell=none", "--", "/bin/sleep", "60")
	return &workspace{s, created.ID, created.Windows[0].Blocks[0]}
}

func givenWorkspace(t *testing.T, options ...string) *workspace {
	t.Helper()
	w := givenServer(t, options...).create("work")
	t.Setenv("REX_BLOCK", w.block)
	return w
}

func (s *server) sessions() []rex.Session {
	s.t.Helper()
	var list struct{ Sessions []rex.Session }
	s.read(&list, "ls", "--json")
	return list.Sessions
}

func (s *server) thenSessions(names ...string) {
	s.t.Helper()
	var got []string
	for _, session := range s.sessions() {
		got = append(got, session.Label)
	}
	slices.Sort(names)
	slices.Sort(got)
	thenEqual(s.t, names, got)
}

func givenDisconnectedApp(t *testing.T) *rex.Service {
	t.Helper()
	t.Setenv("REX_CLIENT", "client:00000000-0000-0000-0000-000000000001")
	return rex.NewService()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func thenError(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Fatalf("want error containing %q, got %v", message, err)
	}
}

func thenEqual(t *testing.T, want, got any) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("unexpected result (-want +got):\n%s", diff)
	}
}
