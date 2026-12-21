package rex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zkhvan/z/pkg/exec"
)

type Service struct {
	client *Client
	target string
	popups map[string]PopupDefinition
}

func NewService() *Service {
	return &Service{client: NewClient(exec.New()), target: os.Getenv("REX_CLIENT")}
}

func NewPopupService(cfg PopupConfig) (*Service, error) {
	popups, err := loadPopups(cfg)
	if err != nil {
		return nil, err
	}
	s := NewService()
	s.popups = popups
	return s, nil
}

func (s *Service) targetApp(ctx context.Context) (string, error) {
	if s.target != "" {
		return s.target, nil
	}
	return s.client.soleApp(ctx)
}

// Sessions lists local workspaces alphabetically, including the current one.
func (s *Service) Sessions(ctx context.Context) ([]Session, error) {
	sessions, err := s.client.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	sessions = slices.DeleteFunc(sessions, func(session Session) bool { return session.Label == quickSession })
	sortSessions(sessions)
	return sessions, nil
}

func sortSessions(sessions []Session) {
	slices.SortFunc(sessions, func(a, b Session) int {
		if a.Label == b.Label {
			return strings.Compare(a.ID, b.ID)
		}
		return strings.Compare(a.Label, b.Label)
	})
}

var (
	ErrSessionNotFound = errors.New("session not found in Rex")
	errSessionChanged  = errors.New("current Rex session changed; refusing to kill the confirmed session")
)

func byLabel(sessions []Session, name string) (Session, error) {
	var match Session
	for _, session := range sessions {
		if session.Label != name {
			continue
		}
		if match.ID != "" {
			return Session{}, fmt.Errorf(
				"multiple Rex sessions named %q; rename one or use a full ID from 'rex ls --json'", name,
			)
		}
		match = session
	}
	if match.ID == "" {
		return Session{}, fmt.Errorf("%w: %q", ErrSessionNotFound, name)
	}
	return match, nil
}

func (s *Service) ResolveSession(ctx context.Context, target string) (Session, error) {
	sessions, err := s.Sessions(ctx)
	if err != nil {
		return Session{}, err
	}
	return resolveSession(sessions, target)
}

func resolveSession(sessions []Session, target string) (Session, error) {
	for _, session := range sessions {
		if session.ID == target {
			return session, nil
		}
	}
	if strings.HasPrefix(target, "session:") {
		return Session{}, fmt.Errorf("%w: %q", ErrSessionNotFound, target)
	}
	return byLabel(sessions, target)
}

// KillSession rechecks the initiating pane immediately before a guarded kill.
// This is best-effort: Rex cannot condition session.destroy on block membership.
func (s *Service) KillSession(ctx context.Context, target string, requireCurrent bool) error {
	info, err := s.client.Whoami(ctx)
	if err != nil {
		return err
	}
	if target == "" {
		if info.SessionID == "" {
			return errors.New("no current Rex session; specify a session label or full ID")
		}
		target = info.SessionID
	}
	sessions, err := s.Sessions(ctx)
	if err != nil {
		return err
	}
	victim, err := resolveSession(sessions, target)
	if err != nil {
		return err
	}

	if requireCurrent && (info.BlockID == "" || victim.ID != info.SessionID) {
		return errSessionChanged
	}
	if victim.ID != info.SessionID {
		return s.client.KillSession(ctx, victim.ID)
	}

	for _, next := range sessions {
		if next.ID != victim.ID {
			if err := s.Switch(ctx, next); err != nil {
				return fmt.Errorf("kept %q open: could not switch to %q: %w", victim.Label, next.Label, err)
			}
			break
		}
	}
	if requireCurrent {
		current, err := s.client.Whoami(ctx)
		if err != nil {
			return fmt.Errorf("verify initiating Rex pane before kill: %w", err)
		}
		if current.InstanceID != info.InstanceID || current.BlockID != info.BlockID || current.SessionID != victim.ID {
			return errSessionChanged
		}
	}
	return s.client.KillSession(ctx, victim.ID)
}

func (s *Service) Switch(ctx context.Context, session Session) error {
	app, err := s.targetApp(ctx)
	if err != nil {
		return err
	}
	return s.client.SelectSession(ctx, app, session.ID)
}

// OpenSession uses exact labels, never treating a project's name as a resource ID.
func (s *Service) OpenSession(ctx context.Context, name, dir string) error {
	if name == quickSession {
		return errors.New("quick-terminal is reserved by Rex")
	}
	app, err := s.targetApp(ctx)
	if err != nil {
		return err
	}
	session, created, err := s.findOrCreate(ctx, name, dir)
	if err != nil {
		return err
	}
	if err := s.client.SelectSession(ctx, app, session.ID); err != nil {
		if created {
			return fmt.Errorf("created Rex session %q (%s) but could not switch: %w", name, session.ID, err)
		}
		return err
	}
	return nil
}

func (s *Service) findOrCreate(ctx context.Context, name, dir string) (Session, bool, error) {
	info, err := s.client.Whoami(ctx)
	if err != nil {
		return Session{}, false, err
	}
	unlock, err := lockResource(ctx, info.InstanceID, "session", name)
	if err != nil {
		return Session{}, false, fmt.Errorf("lock Rex session %q: %w", name, err)
	}
	defer unlock()

	sessions, err := s.client.ListSessions(ctx)
	if err != nil {
		return Session{}, false, err
	}
	session, err := byLabel(sessions, name)
	if !errors.Is(err, ErrSessionNotFound) {
		return session, false, err
	}

	if dir == "" {
		return Session{}, false, fmt.Errorf("missing starting directory")
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return Session{}, false, err
	}
	stat, err := os.Stat(dir)
	if err != nil {
		return Session{}, false, err
	}
	if !stat.IsDir() {
		return Session{}, false, fmt.Errorf("%q is not a directory", dir)
	}
	session, err = s.client.CreateSession(ctx, name, dir)
	return session, err == nil, err
}
