package rex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const popupPrefix = "z:popup:"

func (s *Service) popupLabel(name string) string {
	if def, ok := s.popups[name]; ok {
		return def.Label
	}
	return popupPrefix + name
}

func validLabel(label string) bool {
	return label != "" && label == strings.TrimSpace(label) && strings.IndexFunc(label, unicode.IsControl) < 0 &&
		utf8.RuneCountInString(label) <= 128
}

func (s *Service) popupNames() (map[string]string, error) {
	names := make(map[string]string, len(s.popups))
	for name, def := range s.popups {
		label := def.Label
		if !validLabel(name) || !validLabel(label) || strings.HasPrefix(label, "z:") {
			return nil, fmt.Errorf("invalid Rex popup label %q for %q", label, name)
		}
		if _, exists := names[label]; exists {
			return nil, fmt.Errorf("duplicate Rex popup label %q in rex.popups", label)
		}
		names[label] = name
	}
	return names, nil
}

func (s *Service) popupContext(ctx context.Context) (Identity, error) {
	info, err := s.client.Whoami(ctx)
	if err != nil {
		return Identity{}, err
	}
	if info.SessionID == "" || info.WindowID == "" || info.BlockID == "" {
		return Identity{}, errors.New("run this command from a Rex terminal")
	}
	if origin := os.Getenv("Z_REX_ORIGIN_BLOCK"); origin != "" {
		info.BlockID = origin
	}
	return info, nil
}

func (s *Service) ListPopups(ctx context.Context) ([]string, error) {
	info, err := s.popupContext(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := s.popupNames()
	if err != nil {
		return nil, err
	}
	view, err := s.client.View(ctx, info.SessionID)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, window := range view.Windows {
		for _, layer := range window.Layers {
			if layer.Kind != floatingLayer {
				continue
			}
			for _, block := range layer.Blocks {
				if block.Flavor != terminalFlavor {
					continue
				}
				name, ok := strings.CutPrefix(block.Label, popupPrefix)
				if !ok {
					name = labels[block.Label]
				}
				if name != "" {
					names = append(names, name)
				}
			}
		}
	}
	slices.Sort(names)
	return names, nil
}

func (s *Service) withLockedPopup(ctx context.Context, name string, action func(Identity, Block) error) error {
	if _, err := s.popupNames(); err != nil {
		return err
	}
	label := s.popupLabel(name)
	if !validLabel(name) || !validLabel(label) {
		return fmt.Errorf("invalid popup name %q", name)
	}
	info, err := s.popupContext(ctx)
	if err != nil {
		return err
	}
	unlock, err := lockResource(ctx, info.InstanceID, info.SessionID, popupPrefix+name)
	if err != nil {
		return fmt.Errorf("lock Rex popup %q: %w", name, err)
	}
	defer unlock()

	blocks, err := s.client.ListBlocks(ctx, info.SessionID)
	if err != nil {
		return err
	}
	var match Block
	for _, block := range blocks {
		if block.Label != label && block.Label != popupPrefix+name {
			continue
		}
		if match.ID != "" || block.Flavor != terminalFlavor {
			return fmt.Errorf("conflicting Rex blocks labeled %q; inspect 'rex block ls' before retrying", label)
		}
		match = block
	}
	return action(info, match)
}

func (s *Service) KillPopup(ctx context.Context, name string) error {
	return s.withLockedPopup(ctx, name, func(info Identity, popup Block) error {
		if popup.ID == "" {
			return fmt.Errorf("popup %q not found", name)
		}
		view, err := s.client.View(ctx, info.SessionID)
		if err != nil {
			return err
		}
		if _, _, err := popupLayer(view, popup); err != nil {
			return err
		}
		return s.client.CloseBlocks(ctx, info.SessionID, popup.ID)
	})
}

func (s *Service) UsePopup(ctx context.Context, name string, command []string) error {
	return s.usePopup(ctx, name, command, true)
}

func (s *Service) usePopup(ctx context.Context, name string, command []string, toggle bool) error {
	return s.withLockedPopup(ctx, name, func(info Identity, popup Block) error {
		if popup.ID == "" {
			return s.createPopup(ctx, info, name, command)
		}
		if popup.Placement != "placed" {
			return fmt.Errorf("popup %q is detached; reattach block %s before toggling", name, popup.ID)
		}
		view, err := s.client.View(ctx, info.SessionID)
		if err != nil {
			return err
		}
		layer, focused, err := popupLayer(view, popup)
		if err != nil {
			return err
		}
		if label := s.popupLabel(name); label != popup.Label {
			if err := s.client.SetBlockLabel(ctx, info.SessionID, popup.ID, label); err != nil {
				return err
			}
		}
		if popup.WindowID != info.WindowID {
			return s.movePopup(ctx, info, layer)
		}
		if toggle && focused && layer.State != "minimized" {
			return s.client.SetLayerState(ctx, info.SessionID, layer.ID, "minimized", false)
		}
		return s.client.SetLayerState(ctx, info.SessionID, layer.ID, "normal", true)
	})
}

func popupLayer(view View, popup Block) (Layer, bool, error) {
	for _, window := range view.Windows {
		if window.ID != popup.WindowID {
			continue
		}
		for _, layer := range window.Layers {
			if layer.Kind != floatingLayer || layer.ID == "" {
				continue
			}
			var found, focused bool
			for _, block := range layer.Blocks {
				found = found || (block.ID == popup.ID && block.Label == popup.Label)
				focused = focused || block.ID == window.FocusedBlockID
			}
			if found {
				return layer, focused && view.ActiveWindowID == window.ID, nil
			}
		}
	}
	return Layer{}, false, fmt.Errorf("%q must be in a floating layer; no panes changed", popup.Label)
}

func (s *Service) createPopup(ctx context.Context, info Identity, name string, command []string) error {
	spec, err := s.terminal(ctx, info, name, command)
	if err != nil {
		return err
	}
	spec.Label = s.popupLabel(name)
	_, err = s.client.NewTerminalLayer(ctx, info.SessionID, spec)
	return err
}
