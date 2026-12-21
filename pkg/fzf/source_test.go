package fzf

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestFromSlice(t *testing.T) {
	for _, items := range [][]int{nil, {}, {3, 1, 3, 2}} {
		var got []int
		err := FromSlice(items)(t.Context(), func(n int) bool {
			got = append(got, n)
			return true
		})
		if err != nil || !slices.Equal(got, items) {
			t.Fatalf("got %v, %v; want %v", got, err, items)
		}
	}
}

func TestFromSliceStopsOnRejection(t *testing.T) {
	var got []int
	err := FromSlice([]int{1, 2, 3})(t.Context(), func(n int) bool {
		got = append(got, n)
		return n < 2
	})
	if err != nil || !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("got %v, %v; want [1 2]", got, err)
	}
}

func TestFromSliceStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var got []int
	err := FromSlice([]int{1, 2, 3})(ctx, func(n int) bool {
		got = append(got, n)
		cancel()
		return true
	})
	if !errors.Is(err, context.Canceled) || !slices.Equal(got, []int{1}) {
		t.Fatalf("got %v, %v; want [1], context canceled", got, err)
	}
}
