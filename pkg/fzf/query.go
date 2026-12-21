package fzf

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func Query(ctx context.Context, prompt string) (string, error) {
	cmd := exec.CommandContext(ctx, "fzf", "--disabled", "--no-info", "--no-multi",
		"--prompt", prompt, "--bind", "enter:print-query")
	cmd.Stdin = strings.NewReader("")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 130 {
			return "", ErrCanceled
		}
		return "", fmt.Errorf("fzf input: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
