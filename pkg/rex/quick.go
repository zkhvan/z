package rex

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	quickSession = "quick-terminal"
	quickPicker  = "z:session-picker"
)

var errQuickNotReady = errors.New("no local Quick Terminal window owned by the originating Rex app")

func (c *Client) toggleQuick(ctx context.Context, app string) error {
	return c.run(ctx, nil, "-C", app, "do", "client.quick_terminal.toggle")
}

// The Mac app creates this session lazily. A client action only toggles the
// panel; it doesn't return its session ID or accept a command to run there.
func (s *Service) quickSession(ctx context.Context) (Session, error) {
	list, err := s.client.ListSessions(ctx)
	if err != nil {
		return Session{}, err
	}
	return byLabel(list, quickSession)
}

func (s *Service) OpenQuickPicker(ctx context.Context) error {
	app, err := s.targetApp(ctx)
	if err != nil {
		return err
	}
	info, err := s.client.Whoami(ctx)
	if err != nil {
		return err
	}
	origin := cmp.Or(os.Getenv("Z_REX_ORIGIN_SESSION"), info.SessionID)
	unlock, err := lockResource(ctx, info.InstanceID, "picker", quickSession)
	if err != nil {
		return err
	}
	defer unlock()

	quick, err := s.quickSession(ctx)
	cold := errors.Is(err, ErrSessionNotFound)
	if cold {
		if err = s.client.toggleQuick(ctx, app); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	ready, stopPolling := context.WithTimeout(ctx, 3*time.Second)
	quick, window, picker, err := s.quickTarget(ready, quick, app)
	stopPolling()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("%w; set Quick Terminal's host to This Mac", errQuickNotReady)
		}
		return err
	}
	inside := origin == quick.ID
	var createdPicker CreatedLayer
	if picker != "" {
		if err = s.client.SetLayerState(ctx, quick.ID, picker, "normal", true); err != nil {
			return err
		}
	} else {
		spec, specErr := quickSpec(window, app, origin, quick.ID)
		if specErr != nil {
			return specErr
		}
		if createdPicker, err = s.client.NewTerminalLayer(ctx, quick.ID, spec); err != nil {
			return err
		}
	}
	if cold || inside {
		return nil
	}
	err = s.client.toggleQuick(ctx, app)
	if err != nil && len(createdPicker.BlockIDs) > 0 {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		err = errors.Join(err, s.client.CloseBlocks(cleanup, quick.ID, createdPicker.BlockIDs...))
	}
	return err
}

func (s *Service) quickTarget(ctx context.Context, quick Session, app string) (Session, string, string, error) {
	cold := quick.ID == ""
	for {
		if quick.ID == "" {
			var err error
			quick, err = s.quickSession(ctx)
			if err != nil && !errors.Is(err, ErrSessionNotFound) {
				return Session{}, "", "", err
			}
		}
		if quick.ID != "" {
			view, err := s.client.View(ctx, quick.ID)
			if err != nil {
				return Session{}, "", "", err
			}
			window, picker, err := quickWindow(view, app)
			if !cold || !errors.Is(err, errQuickNotReady) {
				return quick, window, picker, err
			}
		}
		select {
		case <-ctx.Done():
			return Session{}, "", "", ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
	}
}

func quickWindow(view View, app string) (windowID, layerID string, err error) {
	for _, window := range view.Windows {
		if window.ID != view.ActiveWindowID || window.ID == "" {
			continue
		}
		owned := false
		for _, layer := range window.Layers {
			for _, block := range layer.Blocks {
				if layer.Kind == "tiled" && block.Owner == app {
					owned = true
				}
				if block.Label == quickPicker {
					if layer.Kind != floatingLayer || len(layer.Blocks) != 1 || layer.ID == "" || layerID != "" ||
						(block.Owner != "" && block.Owner != app) {
						return "", "", errors.New("conflicting Quick Terminal picker blocks")
					}
					layerID = layer.ID
				}
			}
		}
		if owned {
			return window.ID, layerID, nil
		}
	}
	return "", "", errQuickNotReady
}

func quickSpec(window, app, origin, session string) (TerminalLayer, error) {
	binary, err := os.Executable()
	if err != nil {
		return TerminalLayer{}, err
	}
	env := map[string]string{"REX_CLIENT": app, "Z_REX_ORIGIN_SESSION": origin}
	if origin != session {
		env["Z_REX_QUICK_SESSION"] = session
	}
	for _, key := range []string{
		"XDG_CONFIG_HOME", "FZF_DEFAULT_OPTS", "FZF_DEFAULT_OPTS_FILE", "Z_REX_CONNECTED_SESSIONS",
	} {
		if value := os.Getenv(key); value != "" {
			env[key] = value
		}
	}
	return TerminalLayer{
		WindowID: window, Bounds: [4]float64{0, 0, 1, 1}, Focus: true, Label: quickPicker,
		Command: []string{binary, "rex", "session", "use"}, Env: env,
		PathPrepend: filepath.SplitList(os.Getenv("PATH")),
	}, nil
}

// DismissQuickPicker runs inside the picker, before switching hosts. The Mac
// offers a toggle, not a hide action. Never toggle from an ordinary CLI call,
// an already-open Quick Terminal shell, or a pane that lost layer focus.
func (s *Service) DismissQuickPicker(ctx context.Context) error {
	session, id := os.Getenv("Z_REX_QUICK_SESSION"), os.Getenv("REX_BLOCK")
	if session == "" || id == "" || s.target == "" || ctx.Err() != nil {
		return nil
	}
	view, err := s.client.View(ctx, session)
	if err != nil {
		return fmt.Errorf("check Quick Terminal focus: %w", err)
	}
	for _, w := range view.Windows {
		if w.ID != view.ActiveWindowID || w.FocusedBlockID != id {
			continue
		}
		for _, l := range w.Layers {
			if l.Kind == floatingLayer && l.State != "minimized" && len(l.Blocks) == 1 {
				b := l.Blocks[0]
				if b.ID == id && b.Label == quickPicker && b.Owner == s.target {
					return s.client.toggleQuick(ctx, s.target)
				}
			}
		}
	}
	return nil
}
