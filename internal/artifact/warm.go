// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package artifact

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/myriarch/myriarch/internal/domain"
)

// RunWarm (every replica) keeps the local artifact cache warm: shortly after the start, when another replica reports a
// ready artifact, and every prefetchInterval it fetches the files of the prefetch set (see WarmOnce). It stops when ctx
// ends.
func (c *Cache) RunWarm(ctx context.Context) error {
	// A moment after startup so that the replica is serving before it downloads.
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(15 * time.Second):
	}
	for {
		if err := c.WarmOnce(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("artifact warm pass finished with errors", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-c.warmKick:
		case <-time.After(prefetchInterval):
		}
	}
}

// WarmOnce makes one pass of the warm job: for every entry of the prefetch set whose record is ready and servable it
// makes sure that this replica has the file (it shares the fetch with the download requests), and it evicts old files
// afterwards, like the leader's prefetch does. It creates no records: the leader's prefetch, Prepare or the first
// request does, and the next pass fetches the file. A missing or not ready record is skipped. Downloads are limited to
// maxConcurrentDownloads at a time per replica; the pass fetches one file after the other.
func (c *Cache) WarmOnce(ctx context.Context) error {
	entries, protected, errs, err := c.prefetchSet(ctx)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.warmEntry(ctx, e); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.log.Warn("artifact warm failed", "distribution", e.dist, "version", e.version, "os", e.plat.os, "arch", e.plat.arch, "error", err)
			errs = append(errs, fmt.Errorf("%s %s %s/%s: %w", e.dist, e.version, e.plat.os, e.plat.arch, err))
		}
	}
	if err := c.Evict(ctx, protected); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (c *Cache) warmEntry(ctx context.Context, e prefetchEntry) error {
	s, err := newSpec(e.dist, e.version, e.plat.os, e.plat.arch)
	if err != nil {
		return err
	}
	rec, err := c.deps.Store.Artifacts().Find(ctx, s.dist, s.version, s.os, s.arch, s.format)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !c.servable(rec) {
		return nil
	}
	return c.ensureLocal(ctx, rec, c.path(rec))
}

// kickWarm asks the warm job for a pass soon (several requests coalesce into one).
func (c *Cache) kickWarm() {
	select {
	case c.warmKick <- struct{}{}:
	default:
	}
}
