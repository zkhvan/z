package rex

import (
	"context"
	"fmt"
	"slices"
)

const floatingLayer = "floating"

type Layout struct {
	BlockID string `json:"block_id"`
	Split   *struct {
		Direction     string  `json:"direction"`
		Ratio         float64 `json:"ratio"`
		Before, After Layout
	} `json:"split"`
}

type Layer struct {
	Layout Layout     `json:"layout"`
	ID     string     `json:"layer_id"`
	Kind   string     `json:"kind"`
	State  string     `json:"state"`
	Bounds [4]float64 `json:"bounds"`
	Blocks []Block    `json:"blocks"`
}

type Window struct {
	ID             string  `json:"window_id"`
	FocusedBlockID string  `json:"focused_block_id"`
	Layers         []Layer `json:"layers"`
}

type View struct {
	ActiveWindowID string   `json:"active_window_id"`
	Windows        []Window `json:"windows"`
}

func (c *Client) View(ctx context.Context, sessionID string) (View, error) {
	var view View
	err := c.run(ctx, &view, "api", "call", "-s", sessionID, "session.view")
	return view, err
}

type TerminalLayer struct {
	WindowID    string
	Bounds      [4]float64
	Focus       bool
	Label       string
	Cwd         string
	Command     []string
	PathPrepend []string
	Env         map[string]string
}

type CreatedLayer struct {
	ID       string   `json:"layer_id"`
	BlockIDs []string `json:"block_ids"`
}

func (spec TerminalLayer) layout() map[string]any {
	options := map[string]any{}
	if spec.Cwd != "" {
		options["cwd"] = spec.Cwd
	}
	if len(spec.Command) > 0 {
		options["command"] = spec.Command
		options["shell"] = "none"
		options["login"] = false
		options["exit"] = map[string]bool{"on_completion": true}
	}
	if len(spec.PathPrepend) > 0 {
		options["path_prepend"] = spec.PathPrepend
	}
	if len(spec.Env) > 0 {
		options["env"] = spec.Env
	}
	block := map[string]any{"flavor": terminalFlavor, "options": options}
	if spec.Label != "" {
		block["label"] = spec.Label
	}
	return map[string]any{"block": block}
}

func (c *Client) NewTerminalLayer(ctx context.Context, sessionID string, spec TerminalLayer) (CreatedLayer, error) {
	return c.newLayer(ctx, sessionID, spec, spec.layout(), 1)
}

func (c *Client) newLayer(ctx context.Context, sessionID string, spec TerminalLayer,
	layout map[string]any, count int,
) (CreatedLayer, error) {
	args := map[string]any{
		"window_id": spec.WindowID, "bounds": spec.Bounds, "focus": spec.Focus, "layout": layout,
	}
	var out CreatedLayer
	if err := c.call(ctx, sessionID, "session.new_layer", args, &out); err != nil {
		return CreatedLayer{}, err
	}
	if out.ID == "" || len(out.BlockIDs) != count || slices.Contains(out.BlockIDs, "") {
		return CreatedLayer{}, fmt.Errorf("rex session.new_layer: expected %d blocks and a layer ID", count)
	}
	return out, nil
}

func (c *Client) SetLayerState(ctx context.Context, sessionID, layerID, state string, focus bool) error {
	return c.call(ctx, sessionID, "session.set_layer_state", map[string]any{
		"layer_id": layerID, "state": state, "focus": focus,
	}, nil)
}
