package popup

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zkhvan/z/pkg/fzf"
	"github.com/zkhvan/z/pkg/rex"
)

func launch(ctx context.Context, service *rex.Service) error {
	choices, err := service.PopupChoices(ctx)
	if err != nil {
		return err
	}
	choices = append(choices, rex.PopupChoice{Label: "Custom command…"})
	choice, err := fzf.One(ctx, fzf.FromSlice(choices),
		fzf.WithPrompt[rex.PopupChoice]("Popups > "),
		fzf.WithIterator(formatChoice),
	)
	if errors.Is(err, fzf.ErrCanceled) {
		return nil
	}
	if err != nil {
		return err
	}
	if choice.Name != "" {
		return service.OpenPopup(ctx, choice.Name, nil)
	}

	line, err := fzf.Query(ctx, "Shell command > ")
	if errors.Is(err, fzf.ErrCanceled) {
		return nil
	}
	if err != nil || line == "" {
		return err
	}
	return service.OpenCustomPopup(ctx, []string{"/bin/sh", "-c", line})
}

func formatChoice(choice rex.PopupChoice, _ int) string {
	if choice.Name == "" {
		return choice.Label
	}
	status := "○ New"
	if choice.Running {
		status = "● Running"
	}
	program := strings.Join(strings.Fields(choice.Program), " ")
	return fmt.Sprintf("%-18s  %-16s  %s", choice.Label, program, status)
}
