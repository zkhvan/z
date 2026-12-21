package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
)

func remoteArgs(host string, args ...string) []string {
	return append([]string{"-S", host, "--autostart=false"}, args...)
}

func (c *Client) undiscoveredHostAliases(ctx context.Context, connected map[string][]Session) ([][]string, error) {
	var result struct {
		Hosts []struct {
			Host struct {
				Label     string   `json:"label"`
				Endpoints []string `json:"endpoints"`
			} `json:"host"`
		} `json:"hosts"`
	}
	if err := c.run(ctx, &result, "hosts", "--json"); err != nil {
		return nil, err
	}
	groups := make(map[string][]string)
	for _, entry := range result.Hosts {
		h := entry.Host
		if h.Label == "" {
			continue
		}
		key := strings.Join(h.Endpoints, "\x00")
		if key == "" {
			key = h.Label
		}
		if slices.Contains(h.Endpoints, "ssh://"+h.Label) {
			groups[key] = append([]string{h.Label}, groups[key]...)
		} else {
			groups[key] = append(groups[key], h.Label)
		}
	}
	var hosts [][]string
	for _, aliases := range groups {
		if !slices.ContainsFunc(aliases, func(name string) bool { return len(connected[name]) > 0 }) {
			hosts = append(hosts, aliases)
		}
	}
	return hosts, nil
}

// PickerSessions emits local sessions first and each reachable host as it
// answers. No other session operation implicitly searches remote machines.
func (s *Service) PickerSessions(ctx context.Context, emit func(string, []Session) bool) error {
	local, err := s.client.ListSessions(ctx)
	if err != nil {
		return err
	}
	info, err := s.client.Whoami(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{info.SessionID: true, os.Getenv("Z_REX_ORIGIN_SESSION"): true}
	show := func(host string, sessions []Session) bool {
		sessions = slices.DeleteFunc(sessions, func(session Session) bool {
			duplicate := seen[session.ID]
			seen[session.ID] = true
			return duplicate || session.Label == quickSession
		})
		sortSessions(sessions)
		return len(sessions) == 0 || emit(host, sessions)
	}
	if !show("", local) {
		return nil
	}

	var connected map[string][]Session
	if raw := os.Getenv("Z_REX_CONNECTED_SESSIONS"); raw != "" {
		if err = json.Unmarshal([]byte(raw), &connected); err != nil {
			slog.Warn("Ignoring invalid Z_REX_CONNECTED_SESSIONS; checking saved Rex hosts instead")
			connected = nil
		}
		for _, host := range slices.Sorted(maps.Keys(connected)) {
			if !show(host, slices.Clone(connected[host])) {
				return nil
			}
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	hosts, err := s.client.undiscoveredHostAliases(ctx, connected)
	if err != nil {
		return nil
	}
	type batch struct {
		host string
		rows []Session
	}
	results := make(chan batch, len(hosts))
	for _, aliases := range hosts {
		go func() {
			for _, host := range aliases {
				if rows, listErr := s.client.listSessions(ctx, host); listErr == nil {
					results <- batch{host, rows}
					return
				}
			}
			results <- batch{}
		}()
	}
	for range hosts {
		select {
		case <-ctx.Done():
			return nil
		case result := <-results:
			if !show(result.host, result.rows) {
				return nil
			}
		}
	}
	return nil
}

func (s *Service) originApp(ctx context.Context) (appClient, error) {
	apps, err := s.client.apps(ctx, "")
	if err != nil {
		return appClient{}, err
	}
	sole := len(apps) == 1 && s.target == ""
	for _, app := range apps {
		if app.ID != s.target && !sole {
			continue
		}
		if app.Info.Label != "" {
			_, err = appByLabel(apps, app.Info.Label)
			return app, err
		}
	}
	return appClient{}, errors.New("remote selection needs a labeled Rex app; check REX_CLIENT and 'rex client ls'")
}

func appByLabel(apps []appClient, label string) (string, error) {
	var id string
	for _, app := range apps {
		if app.Info.Label == label {
			if id != "" {
				return "", fmt.Errorf("multiple Rex apps labeled %q; refusing to guess", label)
			}
			id = app.ID
		}
	}
	return id, nil
}

func (s *Service) SwitchRemote(ctx context.Context, host, sessionID string) error {
	if host == "" || !strings.HasPrefix(sessionID, "session:") {
		return errors.New("remote selection requires a Rex host and full session ID")
	}
	origin, err := s.originApp(ctx)
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 4; attempt++ {
		apps, listErr := s.client.apps(ctx, host)
		if listErr != nil {
			return listErr
		}
		id, matchErr := appByLabel(apps, origin.Info.Label)
		if matchErr != nil {
			return matchErr
		}
		if id != "" {
			args := remoteArgs(host, "-C", id, "do", "session.select", "session_id="+sessionID)
			return s.client.run(ctx, nil, args...)
		}
		if attempt == 0 {
			if err = s.client.run(ctx, nil, "-C", origin.ID, "do", "client.host.connect", "host="+host); err != nil {
				return err
			}
		} else if attempt < 3 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	return fmt.Errorf("the Rex app %q did not connect to %s", origin.Info.Label, host)
}
