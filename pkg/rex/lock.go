//go:build darwin || linux

package rex

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Closing the file releases the advisory lock. Keep the empty file: unlinking
// it could let a new caller lock a different inode while another is waiting.
func lockResource(ctx context.Context, server, kind, name string) (func(), error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, "z", "rex", "locks")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(server + "\x00" + kind + "\x00" + name))
	path := filepath.Join(dir, fmt.Sprintf("%x.lock", key))
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}

	release := func() { _ = syscall.Close(fd) }
	for {
		err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			release()
			return nil, err
		}
		select {
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}
