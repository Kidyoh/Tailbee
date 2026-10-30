package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// ApplyRetention enforces age and size limits. Whole day shards are dropped for the global
// limits; per-source rules delete matching rows inside the remaining shards.
func (s *Store) ApplyRetention(ctx context.Context, p storage.RetentionPolicy, now time.Time) error {
	today := dayStart(now)
	if p.MaxAge > 0 {
		cutoff := now.Add(-p.MaxAge)
		for _, sh := range s.shardsDesc(time.Time{}, time.Time{}) {
			if !sh.day.Add(24*time.Hour).After(cutoff) && sh.day.Before(today) {
				if err := s.dropShard(sh, "age"); err != nil {
					return err
				}
			}
		}
		if err := s.deleteRollups(ctx, "", nil, cutoff); err != nil {
			return err
		}
		if err := s.pruneIntel(ctx, cutoff); err != nil {
			return err
		}
	}

	if p.MaxBytes > 0 {
		shards := s.shardsDesc(time.Time{}, time.Time{})
		var total int64
		for _, sh := range shards {
			total += shardBytes(sh.path)
		}
		for i := len(shards) - 1; i >= 0 && total > p.MaxBytes; i-- {
			sh := shards[i]
			if !sh.day.Before(today) {
				break // never drop the shard currently being written
			}
			total -= shardBytes(sh.path)
			if err := s.dropShard(sh, "size"); err != nil {
				return err
			}
			if err := s.deleteRollups(ctx, "", nil, sh.day.Add(24*time.Hour)); err != nil {
				return err
			}
		}
	}

	for _, rule := range p.Rules {
		if rule.MaxAge <= 0 {
			continue
		}
		ids := s.ruleSources(rule)
		if len(ids) == 0 {
			continue
		}
		cutoff := now.Add(-rule.MaxAge)
		args := make([]any, 0, len(ids)+1)
		for _, id := range ids {
			args = append(args, id)
		}
		args = append(args, cutoff.UnixNano())
		cond := fmt.Sprintf("source_id IN (%s) AND ts < ?", placeholders(len(ids)))
		for _, sh := range s.shardsDesc(time.Time{}, cutoff) {
			if err := deleteRows(ctx, sh, cond, args); err != nil {
				return fmt.Errorf("retention rule on %s: %w", filepath.Base(sh.path), err)
			}
		}
		if err := s.deleteRollups(ctx, fmt.Sprintf("source_id IN (%s) AND ", placeholders(len(ids))), args[:len(ids):len(ids)], cutoff); err != nil {
			return err
		}
	}
	return nil
}

// deleteRollups removes minute and hourly rollups older than cutoff (optionally scoped).
func (s *Store) deleteRollups(ctx context.Context, scope string, args []any, cutoff time.Time) error {
	for _, table := range []string{"rollups", "rollups_hourly"} {
		a := append(append([]any{}, args...), cutoff.Unix())
		if _, err := s.meta.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+scope+"bucket < ?", a...); err != nil {
			return err
		}
	}
	return nil
}

func deleteRows(ctx context.Context, sh *shard, cond string, args []any) error {
	tx, err := sh.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM logs_fts WHERE rowid IN (SELECT id FROM logs WHERE "+cond+")", args...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM logs WHERE "+cond, args...); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ruleSources(rule storage.RetentionRule) []int64 {
	var ids []int64
	for _, c := range s.Sources() {
		if matchRule(rule, &c) {
			ids = append(ids, c.SourceID)
		}
	}
	return ids
}

func matchRule(rule storage.RetentionRule, c *model.Container) bool {
	if rule.Container != "" && !query.Wildcard(rule.Container, c.Name) {
		return false
	}
	if rule.Label != "" {
		k, v, hasValue := strings.Cut(rule.Label, "=")
		got, ok := c.Labels[k]
		if !ok || (hasValue && !query.Wildcard(v, got)) {
			return false
		}
	}
	return rule.Container != "" || rule.Label != ""
}

func (s *Store) dropShard(sh *shard, reason string) error {
	s.mu.Lock()
	delete(s.shards, sh.day.Unix())
	s.mu.Unlock()
	sh.db.Close()
	s.log.Info("retention: dropped shard", "shard", filepath.Base(sh.path), "reason", reason)
	return removeShardFiles(sh.path)
}
