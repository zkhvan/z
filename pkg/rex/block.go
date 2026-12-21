package rex

import (
	"context"
	"fmt"
)

const terminalFlavor = "com.superlogical.terminal.shell"

type Block struct {
	Owner     string `json:"owner"`
	ID        string `json:"block_id"`
	Label     string `json:"label"`
	Flavor    string `json:"flavor"`
	Placement string `json:"placement"`
	WindowID  string `json:"window_id"`
}

func (c *Client) ListBlocks(ctx context.Context, sessionID string) ([]Block, error) {
	var out struct {
		Blocks []Block `json:"blocks"`
	}
	if err := c.run(ctx, &out, "block", "ls", "-s", sessionID, "--json"); err != nil {
		return nil, err
	}
	if out.Blocks == nil {
		return nil, fmt.Errorf("rex block ls: missing blocks")
	}
	for _, block := range out.Blocks {
		if block.ID == "" || block.Label == "" {
			return nil, fmt.Errorf("rex block ls: missing block_id or label")
		}
	}
	return out.Blocks, nil
}

func (c *Client) BlockDirectory(ctx context.Context, sessionID, blockID string) (string, error) {
	type process struct {
		Cwd string `json:"cwd"`
	}
	var out struct {
		Child      process `json:"child"`
		Foreground process `json:"foreground"`
	}
	if err := c.run(ctx, &out, "block", "call", "-s", sessionID, "-b", blockID, "process"); err != nil {
		return "", err
	}
	if out.Foreground.Cwd != "" {
		return out.Foreground.Cwd, nil
	}
	if out.Child.Cwd == "" {
		return "", fmt.Errorf("cannot determine working directory of Rex block %s", blockID)
	}
	return out.Child.Cwd, nil
}

func (c *Client) SetBlockLabel(ctx context.Context, sessionID, blockID, label string) error {
	return c.call(ctx, sessionID, "session.set_block_label", map[string]string{
		"block_id": blockID, "label": label,
	}, nil)
}

func (c *Client) SwapBlocks(ctx context.Context, sessionID, a, b string) error {
	return c.call(ctx, sessionID, "session.swap_blocks", map[string]string{
		"block_id": a, "other_block_id": b,
	}, nil)
}

func (c *Client) CloseBlocks(ctx context.Context, sessionID string, blockIDs ...string) error {
	return c.run(ctx, nil, append([]string{"block", "close", "-s", sessionID}, blockIDs...)...)
}
