package fzf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

var ErrCanceled = errors.New("canceled")

type Binding[T any] struct {
	Key    string
	Action func(item T) error
}

type Options[T any] struct {
	Iterator func(item T, index int) string
	Bindings []Binding[T]
	Header   string
	Prompt   string
}

type Option[T any] func(*Options[T])

func WithIterator[T any](iterator func(item T, index int) string) Option[T] {
	return func(opts *Options[T]) {
		opts.Iterator = iterator
	}
}

func WithBinding[T any](key string, action func(item T) error) Option[T] {
	return func(opts *Options[T]) {
		opts.Bindings = append(opts.Bindings, Binding[T]{
			Key:    key,
			Action: action,
		})
	}
}

func WithPrompt[T any](prompt string) Option[T] {
	return func(opts *Options[T]) { opts.Prompt = prompt }
}

func WithHeader[T any](header string) Option[T] {
	return func(opts *Options[T]) {
		opts.Header = header
	}
}

func One[T any](
	ctx context.Context,
	source Source[T],
	options ...Option[T],
) (T, error) {
	var t T
	opts := &Options[T]{}
	for _, option := range options {
		option(opts)
	}

	if opts.Iterator == nil {
		opts.Iterator = func(item T, _ int) string {
			return fmt.Sprintf("%+v", item)
		}
	}

	args := []string{"--no-multi", "--exit-0", "--bind", "enter:become(echo {+n})"}
	if len(opts.Bindings) > 0 {
		for _, binding := range opts.Bindings {
			args = append(args, "--bind")
			args = append(args, fmt.Sprintf("%s:become(echo {+n} %[1]s)", binding.Key))
		}
	}

	if opts.Prompt != "" {
		args = append(args, "--prompt", opts.Prompt)
	}
	if opts.Header != "" {
		args = append(args, "--header", opts.Header)
	}

	cmd := exec.CommandContext(
		ctx,
		"fzf",
		args...,
	)

	var out bytes.Buffer
	cmd.Stderr = os.Stderr
	cmd.Stdout = &out
	in, err := cmd.StdinPipe()
	if err != nil {
		return t, err
	}
	if err = cmd.Start(); err != nil {
		return t, err
	}

	var items []T
	readCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		defer in.Close()
		done <- source(readCtx, func(item T) bool {
			line := strings.ReplaceAll(opts.Iterator(item, len(items)), "\n", " ")
			if _, writeErr := fmt.Fprintln(in, line); writeErr != nil {
				return false
			}
			items = append(items, item)
			return true
		})
	}()
	err = cmd.Wait()
	cancel()
	if sourceErr := <-done; sourceErr != nil && !errors.Is(sourceErr, context.Canceled) {
		return t, sourceErr
	}
	if err != nil {
		if cmd.ProcessState != nil && (cmd.ProcessState.ExitCode() == 130 || cmd.ProcessState.ExitCode() == 1) {
			return t, ErrCanceled
		}

		return t, fmt.Errorf("error running command %q: %w", cmd.String(), err)
	}

	selected := strings.TrimSpace(out.String())
	parts := strings.Split(selected, " ")
	index, err := strconv.Atoi(parts[0])
	if err != nil {
		return t, fmt.Errorf("error parsing zero-based index %q: %w", selected, err)
	}

	if index < 0 || index >= len(items) {
		return t, fmt.Errorf("fzf returned invalid index %d for %d items", index, len(items))
	}

	if len(parts) > 1 {
		for _, binding := range opts.Bindings {
			if binding.Key == parts[1] {
				return items[index], binding.Action(items[index])
			}
		}
	}

	return items[index], nil
}
