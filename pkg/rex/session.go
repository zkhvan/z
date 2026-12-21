package rex

import (
	"context"
	"fmt"
	"strings"
)

type Session struct {
	ID    string `json:"session_id"`
	Label string `json:"label"`
}

func (c *Client) ListSessions(ctx context.Context) ([]Session, error) {
	return c.listSessions(ctx, "")
}

func (c *Client) listSessions(ctx context.Context, host string) ([]Session, error) {
	args := []string{"ls", "--json"}
	if host != "" {
		args = remoteArgs(host, args...)
	}
	var result struct {
		Sessions []Session `json:"sessions"`
	}
	if err := c.run(ctx, &result, args...); err != nil {
		return nil, err
	}
	if result.Sessions == nil {
		return nil, fmt.Errorf("rex ls: missing sessions")
	}
	for _, session := range result.Sessions {
		if session.ID == "" || session.Label == "" {
			return nil, fmt.Errorf("rex ls: missing session_id or label")
		}
	}
	return result.Sessions, nil
}

func (c *Client) CreateSession(ctx context.Context, name, dir string) (Session, error) {
	if name == "" || strings.TrimSpace(name) != name || strings.HasPrefix(name, "-") {
		return Session{}, fmt.Errorf("invalid Rex session name %q", name)
	}
	var session Session
	if err := c.run(ctx, &session, "new", name, "--cwd", dir, "--json"); err != nil {
		return Session{}, err
	}
	if session.ID == "" {
		return Session{}, fmt.Errorf("rex new: missing session_id")
	}
	session.Label = name
	return session, nil
}

func (c *Client) KillSession(ctx context.Context, sessionID string) error {
	if !strings.HasPrefix(sessionID, "session:") {
		return fmt.Errorf("expected full Rex session ID, got %q", sessionID)
	}
	return c.run(ctx, nil, "kill", sessionID)
}

func (c *Client) SelectSession(ctx context.Context, clientID, sessionID string) error {
	return c.run(ctx, nil, "-C", clientID, "do", "session.select", "session_id="+sessionID)
}
