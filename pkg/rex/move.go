package rex

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

func handoffLayout(node Layout, placeholder map[string]any, ids *[]string) (map[string]any, error) {
	if node.BlockID != "" && node.Split == nil {
		*ids = append(*ids, node.BlockID)
		return placeholder, nil
	}
	split := node.Split
	if split == nil || node.BlockID != "" {
		return nil, errors.New("incomplete Rex popup layout")
	}
	before, err := handoffLayout(split.Before, placeholder, ids)
	if err != nil {
		return nil, err
	}
	after, err := handoffLayout(split.After, placeholder, ids)
	if err != nil {
		return nil, err
	}
	return map[string]any{"split": map[string]any{
		"direction": split.Direction, "ratio": split.Ratio, "before": before, "after": after,
	}}, nil
}

func (s *Service) movePopup(ctx context.Context, info Identity, layer Layer) (err error) {
	spec := TerminalLayer{
		WindowID: info.WindowID, Bounds: layer.Bounds, Label: "z:handoff", Command: []string{"/bin/sleep", "30"},
	}
	tree := layer.Layout
	if len(layer.Blocks) == 1 {
		tree = Layout{BlockID: layer.Blocks[0].ID}
	}
	var ids []string
	layout, err := handoffLayout(tree, spec.layout(), &ids)
	if err != nil {
		return err
	}
	if len(ids) != len(layer.Blocks) {
		return errors.New("popup layout does not match its Rex blocks")
	}
	for _, b := range layer.Blocks {
		if !slices.Contains(ids, b.ID) {
			return fmt.Errorf("missing block %s in Rex popup layout", b.ID)
		}
	}
	dest, err := s.client.newLayer(ctx, info.SessionID, spec, layout, len(ids))
	if err != nil {
		return err
	}
	placeholderIDs := dest.BlockIDs
	defer func() {
		if err != nil {
			err = errors.Join(err, s.undoHandoff(ctx, info, layer.ID, ids, placeholderIDs))
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		err = errors.Join(err, s.client.CloseBlocks(cleanup, info.SessionID, placeholderIDs...))
	}()
	for i, id := range ids {
		if err = s.client.SwapBlocks(ctx, info.SessionID, id, placeholderIDs[i]); err != nil {
			return err
		}
	}
	return s.client.SetLayerState(ctx, info.SessionID, dest.ID, "normal", true)
}

func (s *Service) undoHandoff(ctx context.Context, info Identity, source string, ids, placeholders []string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	view, err := s.client.View(ctx, info.SessionID)
	if err != nil {
		return err
	}
	// Rex follows the focused block across windows during a swap.
	for _, window := range view.Windows {
		if window.ID == info.WindowID && window.ID == view.ActiveWindowID && slices.Contains(ids, window.FocusedBlockID) {
			err = s.client.run(ctx, nil, "focus", "-s", info.SessionID, info.BlockID)
		}
	}
	for _, window := range view.Windows {
		for _, layer := range window.Layers {
			if layer.ID != source {
				continue
			}
			for _, block := range layer.Blocks {
				if i := slices.Index(placeholders, block.ID); i >= 0 {
					err = errors.Join(err, s.client.SwapBlocks(ctx, info.SessionID, ids[i], block.ID))
				}
			}
			return err
		}
	}
	return errors.Join(err, fmt.Errorf("cannot restore popup: original layer %s no longer exists", source))
}
