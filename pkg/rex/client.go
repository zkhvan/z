package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/zkhvan/z/pkg/exec"
)

type Client struct {
	exec exec.Interface
}

func NewClient(executor exec.Interface) *Client {
	return &Client{exec: executor}
}

func (c *Client) run(ctx context.Context, result any, args ...string) error {
	return c.runInput(ctx, nil, result, args...)
}

func (c *Client) runInput(ctx context.Context, input io.Reader, result any, args ...string) error {
	cmd := c.exec.CommandContext(ctx, "rex", args...)

	var stdout, stderr bytes.Buffer
	cmd.SetStdin(input)
	cmd.SetStdout(&stdout)
	cmd.SetStderr(&stderr)

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return fmt.Errorf("%s: %w: %s", cmd.String(), err, detail)
		}
		return fmt.Errorf("%s: %w", cmd.String(), err)
	}

	if result != nil {
		if err := json.Unmarshal(stdout.Bytes(), result); err != nil {
			return fmt.Errorf("decode %s: %w", cmd.String(), err)
		}
	}

	return nil
}

func (c *Client) call(ctx context.Context, sessionID, method string, args, result any) error {
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return c.runInput(ctx, bytes.NewReader(data), result, "api", "call", "-s", sessionID, method, "-")
}

type Identity struct {
	InstanceID string `json:"instance_id"`
	SessionID  string `json:"session_id"`
	WindowID   string `json:"window_id"`
	BlockID    string `json:"block_id"`
}

func (c *Client) Whoami(ctx context.Context) (Identity, error) {
	var info Identity
	if err := c.run(ctx, &info, "whoami", "--json"); err != nil {
		return Identity{}, err
	}
	if info.InstanceID == "" {
		return Identity{}, fmt.Errorf("rex whoami: missing instance_id")
	}
	return info, nil
}

type appClient struct {
	ID    string `json:"client_id"`
	State string `json:"connection_state"`
	Info  struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	} `json:"info"`
}

func (c *Client) apps(ctx context.Context, host string) ([]appClient, error) {
	var result struct {
		Clients []appClient `json:"clients"`
	}
	args := []string{"client", "ls", "--json"}
	if host != "" {
		args = remoteArgs(host, args...)
	}
	if err := c.run(ctx, &result, args...); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(result.Clients, func(client appClient) bool {
		return client.State != "connected" || client.Info.Kind != "app" || client.ID == ""
	}), nil
}

func (c *Client) soleApp(ctx context.Context) (string, error) {
	apps, err := c.apps(ctx, "")
	if err != nil {
		return "", err
	}
	switch len(apps) {
	case 0:
		return "", fmt.Errorf("no Rex app connected")
	case 1:
		return apps[0].ID, nil
	default:
		return "", fmt.Errorf("multiple Rex apps connected; set REX_CLIENT to a client ID from 'rex client ls'")
	}
}
