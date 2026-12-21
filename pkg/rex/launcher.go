package rex

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
)

type PopupConfig interface {
	Get(string) any
	Unmarshal(string, any) error
}

type PopupDefinition struct {
	Label   string   `json:"label"`
	Command []string `json:"command"`
	Width   float64  `json:"width"`
	Height  float64  `json:"height"`
}

func loadPopups(cfg PopupConfig) (map[string]PopupDefinition, error) {
	defs := make(map[string]PopupDefinition)
	if cfg != nil && cfg.Get("rex.popups") != nil {
		if err := cfg.Unmarshal("rex.popups", &defs); err != nil {
			return nil, fmt.Errorf("read rex.popups: %w", err)
		}
	}
	for name, def := range defs {
		if !(def.Width >= 0 && def.Width <= 1 && def.Height >= 0 && def.Height <= 1) {
			return nil, fmt.Errorf("rex.popups.%s: dimensions must be fractions between 0 and 1", name)
		}
		if len(def.Command) != 0 && strings.TrimSpace(def.Command[0]) == "" {
			return nil, fmt.Errorf("rex.popups.%s: missing executable", name)
		}
		def.Label = cmp.Or(def.Label, name)
		defs[name] = def
	}
	return defs, nil
}

type PopupChoice struct {
	Name, Label, Program string
	Running              bool
}

func (s *Service) PopupChoices(ctx context.Context) ([]PopupChoice, error) {
	names, err := s.ListPopups(ctx)
	if err != nil {
		return nil, err
	}
	var choices []PopupChoice
	for name, def := range s.popups {
		program := "shell"
		if len(def.Command) > 0 {
			program = def.Command[0]
		}
		choices = append(choices, PopupChoice{name, def.Label, program, slices.Contains(names, name)})
	}
	for _, name := range names {
		if _, ok := s.popups[name]; !ok {
			choices = append(choices, PopupChoice{Name: name, Label: name, Running: true})
		}
	}
	slices.SortFunc(choices, func(a, b PopupChoice) int {
		if a.Running != b.Running {
			if a.Running {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Label, b.Label)
	})
	return choices, nil
}

func (s *Service) terminal(ctx context.Context, info Identity, name string, command []string) (TerminalLayer, error) {
	dir, err := s.client.BlockDirectory(ctx, info.SessionID, info.BlockID)
	if err != nil {
		return TerminalLayer{}, err
	}
	def := s.popups[name]
	if len(command) == 0 {
		command = def.Command
	}
	w, h := cmp.Or(def.Width, 0.8), cmp.Or(def.Height, 0.75)
	spec := TerminalLayer{
		WindowID: info.WindowID, Bounds: [4]float64{0.5 - w/2, 0.5 - h/2, w, h}, Focus: true,
		Cwd: dir, Command: command,
	}
	if len(command) > 0 {
		spec.Env = make(map[string]string)
		for _, key := range []string{"PATH", "XDG_CONFIG_HOME"} {
			if value := os.Getenv(key); value != "" {
				spec.Env[key] = value
			}
		}
	}
	return spec, nil
}

// OpenCustomPopup always runs the command in a new, unconfigured popup.
func (s *Service) OpenCustomPopup(ctx context.Context, command []string) error {
	for n := 1; ; n++ {
		name := fmt.Sprintf("custom-%d", n)
		if _, reserved := s.popups[name]; reserved {
			continue
		}
		var occupied bool
		err := s.withLockedPopup(ctx, name, func(info Identity, popup Block) error {
			if popup.ID != "" {
				occupied = true
				return nil
			}
			return s.createPopup(ctx, info, name, command)
		})
		if err != nil || !occupied {
			return err
		}
	}
}

// OpenPopup creates or focuses a popup. Unlike the toggle shortcut,
// selecting the focused popup in the launcher never minimizes it.
func (s *Service) OpenPopup(ctx context.Context, name string, command []string) error {
	return s.usePopup(ctx, name, command, false)
}
