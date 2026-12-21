package fzf

import "context"

// Source calls emit serially and stops when emit returns false or ctx is canceled.
type Source[T any] func(ctx context.Context, emit func(T) bool) error

func FromSlice[T any](items []T) Source[T] {
	return func(ctx context.Context, emit func(T) bool) error {
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !emit(item) {
				break
			}
		}
		return nil
	}
}
