//go:build !darwin && !linux

package rex

import (
	"context"
	"errors"
)

func lockResource(context.Context, string, string, string) (func(), error) {
	return nil, errors.New("Rex session creation requires macOS or Linux")
}
