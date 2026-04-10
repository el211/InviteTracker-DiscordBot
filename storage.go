package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Storage interface {
	Close() error
	Init(context.Context) error
	ReplaceInviteCache(context.Context, string, []InviteCacheEntry) error
	UpsertJoin(context.Context, MemberJoinContext) (*MemberRecord, error)
	MarkLeft(context.Context, string, string, time.Time, time.Duration) (*MemberRecord, bool, error)
	GetMemberRecord(context.Context, string, string) (*MemberRecord, error)
	GetInviteStats(context.Context, string, string) (*InviteStats, error)
	GetLeaderboard(context.Context, string, LeaderboardConfig, int, int) ([]LeaderboardEntry, int, error)
	AddBonusInvites(context.Context, BonusAdjustment) error
	RemoveBonusInvites(context.Context, BonusAdjustment) error
	GetAwardedMilestones(context.Context, string, string) (map[string]bool, error)
	RecordMilestoneAward(context.Context, MilestoneAward) error
	CountRecentInviterJoins(context.Context, string, string, time.Time) (int, error)
}

type SQLiteStorage struct {
	db *sql.DB
}

func NewSQLiteStorage(path string) (*SQLiteStorage, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &SQLiteStorage{db: db}, nil
}

func (s *SQLiteStorage) Close() error {
	return s.db.Close()
}

func (s *SQLiteStorage) Init(ctx context.Context) error {
	stmts := []string{
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS inviters (
			guild_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			total_invites INTEGER NOT NULL DEFAULT 0,
			active_invites INTEGER NOT NULL DEFAULT 0,
			left_invites INTEGER NOT NULL DEFAULT 0,
			fake_invites INTEGER NOT NULL DEFAULT 0,
			regular_invites INTEGER NOT NULL DEFAULT 0,
			bonus_invites INTEGER NOT NULL DEFAULT 0,
			active_fake_invites INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (guild_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS invited_members (
			guild_id TEXT NOT NULL,
			member_id TEXT NOT NULL,
			inviter_id TEXT NOT NULL DEFAULT '',
			invite_code TEXT NOT NULL DEFAULT '',
			joined_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			left_at TEXT,
			is_left INTEGER NOT NULL DEFAULT 0,
			is_fake INTEGER NOT NULL DEFAULT 0,
			fake_reason TEXT NOT NULL DEFAULT '',
			unknown_reason TEXT NOT NULL DEFAULT '',
			username TEXT NOT NULL DEFAULT '',
			user_tag TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL,
			PRIMARY KEY (guild_id, member_id)
		);`,
		`CREATE TABLE IF NOT EXISTS milestones_awarded (
			guild_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			milestone_key TEXT NOT NULL,
			threshold_value INTEGER NOT NULL,
			awarded_at TEXT NOT NULL,
			PRIMARY KEY (guild_id, user_id, milestone_key)
		);`,
		`CREATE TABLE IF NOT EXISTS guild_invite_cache (
			guild_id TEXT NOT NULL,
			code TEXT NOT NULL,
			inviter_id TEXT NOT NULL DEFAULT '',
			inviter_name TEXT NOT NULL DEFAULT '',
			uses INTEGER NOT NULL DEFAULT 0,
			temporary INTEGER NOT NULL DEFAULT 0,
			max_uses INTEGER NOT NULL DEFAULT 0,
			channel_id TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (guild_id, code)
		);`,
		`CREATE TABLE IF NOT EXISTS bonus_adjustments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			guild_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			actor_id TEXT NOT NULL DEFAULT '',
			amount INTEGER NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
	}

	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStorage) ReplaceInviteCache(ctx context.Context, guildID string, entries []InviteCacheEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM guild_invite_cache WHERE guild_id = ?`, guildID); err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO guild_invite_cache
		(guild_id, code, inviter_id, inviter_name, uses, temporary, max_uses, channel_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, entry := range entries {
		if _, err := stmt.ExecContext(ctx,
			guildID, entry.Code, entry.InviterID, entry.InviterName, entry.Uses, boolToInt(entry.Temporary),
			entry.MaxUses, entry.ChannelID, entry.CreatedAt.UTC().Format(time.RFC3339Nano), now,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *SQLiteStorage) UpsertJoin(ctx context.Context, join MemberJoinContext) (*MemberRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	existing, err := fetchMemberRecordTx(ctx, tx, join.GuildID, join.MemberID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if existing == nil {
		record := &MemberRecord{
			GuildID:       join.GuildID,
			MemberID:      join.MemberID,
			InviterID:     join.InviterID,
			InviteCode:    join.InviteCode,
			JoinedAt:      join.JoinedAt.UTC(),
			CreatedAt:     join.CreatedAt.UTC(),
			IsFake:        join.IsFake,
			FakeReason:    join.FakeReason,
			UnknownReason: join.UnknownReason,
			Username:      join.Username,
			UserTag:       join.UserTag,
		}

		if _, err := tx.ExecContext(ctx, `INSERT INTO invited_members
			(guild_id, member_id, inviter_id, invite_code, joined_at, created_at, left_at, is_left, is_fake, fake_reason, unknown_reason, username, user_tag, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, NULL, 0, ?, ?, ?, ?, ?, ?)`,
			record.GuildID, record.MemberID, record.InviterID, record.InviteCode,
			record.JoinedAt.Format(time.RFC3339Nano), record.CreatedAt.Format(time.RFC3339Nano),
			boolToInt(record.IsFake), record.FakeReason, record.UnknownReason, record.Username, record.UserTag, now,
		); err != nil {
			return nil, err
		}

		if record.InviterID != "" {
			if err := ensureInviterTx(ctx, tx, record.GuildID, record.InviterID); err != nil {
				return nil, err
			}
			if err := updateInviterStatsTx(ctx, tx, record.GuildID, record.InviterID, 1, 1, 0, boolInt64(record.IsFake), boolInt64(!record.IsFake), boolInt64(record.IsFake)); err != nil {
				return nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return record, nil
	}

	existing.Username = join.Username
	existing.UserTag = join.UserTag
	existing.CreatedAt = join.CreatedAt.UTC()

	if existing.IsLeft {
		if existing.InviterID == "" && join.InviterID != "" {
			existing.InviterID = join.InviterID
			existing.InviteCode = join.InviteCode
			existing.UnknownReason = join.UnknownReason
			existing.IsFake = join.IsFake
			existing.FakeReason = join.FakeReason

			if err := ensureInviterTx(ctx, tx, join.GuildID, join.InviterID); err != nil {
				return nil, err
			}
			if err := updateInviterStatsTx(ctx, tx, join.GuildID, join.InviterID, 1, 1, 0, boolInt64(join.IsFake), boolInt64(!join.IsFake), boolInt64(join.IsFake)); err != nil {
				return nil, err
			}
		} else if existing.InviterID != "" {
			if err := ensureInviterTx(ctx, tx, join.GuildID, existing.InviterID); err != nil {
				return nil, err
			}
			activeFakeDelta := int64(0)
			if existing.IsFake {
				activeFakeDelta = 1
			}
			if err := updateInviterStatsTx(ctx, tx, join.GuildID, existing.InviterID, 0, 1, -1, 0, 0, activeFakeDelta); err != nil {
				return nil, err
			}
		}
		existing.IsLeft = false
		existing.LeftAt = nil
	}

	if existing.InviterID == "" {
		existing.UnknownReason = join.UnknownReason
	}

	existing.JoinedAt = join.JoinedAt.UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE invited_members SET
		inviter_id = ?, invite_code = ?, joined_at = ?, created_at = ?, left_at = NULL, is_left = 0,
		is_fake = ?, fake_reason = ?, unknown_reason = ?, username = ?, user_tag = ?, updated_at = ?
		WHERE guild_id = ? AND member_id = ?`,
		existing.InviterID, existing.InviteCode, existing.JoinedAt.Format(time.RFC3339Nano), existing.CreatedAt.Format(time.RFC3339Nano),
		boolToInt(existing.IsFake), existing.FakeReason, existing.UnknownReason, existing.Username, existing.UserTag, now,
		existing.GuildID, existing.MemberID,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return existing, nil
}

func (s *SQLiteStorage) MarkLeft(ctx context.Context, guildID, memberID string, leftAt time.Time, quickLeaveThreshold time.Duration) (*MemberRecord, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()

	record, err := fetchMemberRecordTx(ctx, tx, guildID, memberID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if record.IsLeft {
		return record, false, tx.Commit()
	}

	record.IsLeft = true
	record.LeftAt = &leftAt
	newFakeFlagged := false
	if !record.IsFake && leftAt.Sub(record.JoinedAt) <= quickLeaveThreshold {
		record.IsFake = true
		if record.FakeReason != "" {
			record.FakeReason += "; "
		}
		record.FakeReason += "left too quickly"
		newFakeFlagged = true
	}

	if _, err := tx.ExecContext(ctx, `UPDATE invited_members SET left_at = ?, is_left = 1, is_fake = ?, fake_reason = ?, updated_at = ?
		WHERE guild_id = ? AND member_id = ?`,
		leftAt.UTC().Format(time.RFC3339Nano), boolToInt(record.IsFake), record.FakeReason, time.Now().UTC().Format(time.RFC3339Nano),
		guildID, memberID,
	); err != nil {
		return nil, false, err
	}

	if record.InviterID != "" {
		if err := ensureInviterTx(ctx, tx, guildID, record.InviterID); err != nil {
			return nil, false, err
		}
		fakeDelta := int64(0)
		regularDelta := int64(0)
		activeFakeDelta := int64(0)
		if newFakeFlagged {
			fakeDelta = 1
			regularDelta = -1
		}
		if record.IsFake {
			activeFakeDelta = -1
		}
		if err := updateInviterStatsTx(ctx, tx, guildID, record.InviterID, 0, -1, 1, fakeDelta, regularDelta, activeFakeDelta); err != nil {
			return nil, false, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return record, newFakeFlagged, nil
}

func (s *SQLiteStorage) GetMemberRecord(ctx context.Context, guildID, memberID string) (*MemberRecord, error) {
	return fetchMemberRecordTx(ctx, s.db, guildID, memberID)
}

func (s *SQLiteStorage) GetInviteStats(ctx context.Context, guildID, userID string) (*InviteStats, error) {
	if userID == "" {
		return &InviteStats{GuildID: guildID}, nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO inviters (guild_id, user_id, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(guild_id, user_id) DO NOTHING`, guildID, userID, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return nil, err
	}

	row := s.db.QueryRowContext(ctx, `SELECT guild_id, user_id, total_invites, active_invites, left_invites, fake_invites, regular_invites, bonus_invites, active_fake_invites
		FROM inviters WHERE guild_id = ? AND user_id = ?`, guildID, userID)

	var stats InviteStats
	if err := row.Scan(&stats.GuildID, &stats.UserID, &stats.TotalInvites, &stats.ActiveInvites, &stats.LeftInvites, &stats.FakeInvites, &stats.RegularInvites, &stats.BonusInvites, &stats.ActiveFakeInvites); err != nil {
		return nil, err
	}
	return &stats, nil
}

func (s *SQLiteStorage) GetLeaderboard(ctx context.Context, guildID string, cfg LeaderboardConfig, page, limit int) ([]LeaderboardEntry, int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, total_invites, active_invites, left_invites, fake_invites, regular_invites, bonus_invites, active_fake_invites
		FROM inviters WHERE guild_id = ?`, guildID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var entries []LeaderboardEntry
	for rows.Next() {
		var stats InviteStats
		stats.GuildID = guildID
		if err := rows.Scan(&stats.UserID, &stats.TotalInvites, &stats.ActiveInvites, &stats.LeftInvites, &stats.FakeInvites, &stats.RegularInvites, &stats.BonusInvites, &stats.ActiveFakeInvites); err != nil {
			return nil, 0, err
		}
		stats.EffectiveScore = ComputeEffectiveScore(stats, cfg)
		entries = append(entries, LeaderboardEntry{
			UserID: stats.UserID,
			Stats:  stats,
			Score:  stats.EffectiveScore,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	sortLeaderboard(entries, cfg)
	total := len(entries)

	start := page * limit
	if start >= total {
		return []LeaderboardEntry{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}

	return entries[start:end], total, nil
}

func (s *SQLiteStorage) AddBonusInvites(ctx context.Context, adj BonusAdjustment) error {
	return s.adjustBonus(ctx, adj, adj.Amount)
}

func (s *SQLiteStorage) RemoveBonusInvites(ctx context.Context, adj BonusAdjustment) error {
	return s.adjustBonus(ctx, adj, -adj.Amount)
}

func (s *SQLiteStorage) adjustBonus(ctx context.Context, adj BonusAdjustment, delta int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := ensureInviterTx(ctx, tx, adj.GuildID, adj.UserID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE inviters SET bonus_invites = CASE WHEN bonus_invites + ? < 0 THEN 0 ELSE bonus_invites + ? END, updated_at = ?
		WHERE guild_id = ? AND user_id = ?`, delta, delta, time.Now().UTC().Format(time.RFC3339Nano), adj.GuildID, adj.UserID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO bonus_adjustments (guild_id, user_id, actor_id, amount, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, adj.GuildID, adj.UserID, adj.ActorID, delta, adj.Reason, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStorage) GetAwardedMilestones(ctx context.Context, guildID, userID string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT milestone_key FROM milestones_awarded WHERE guild_id = ? AND user_id = ?`, guildID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]bool)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out[key] = true
	}
	return out, rows.Err()
}

func (s *SQLiteStorage) RecordMilestoneAward(ctx context.Context, award MilestoneAward) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO milestones_awarded (guild_id, user_id, milestone_key, threshold_value, awarded_at)
		VALUES (?, ?, ?, ?, ?)`,
		award.GuildID, award.UserID, award.MilestoneKey, award.Threshold, award.AwardedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *SQLiteStorage) CountRecentInviterJoins(ctx context.Context, guildID, inviterID string, since time.Time) (int, error) {
	row := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM invited_members
		WHERE guild_id = ? AND inviter_id = ? AND joined_at >= ?`,
		guildID, inviterID, since.UTC().Format(time.RFC3339Nano),
	)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func fetchMemberRecordTx(ctx context.Context, q queryRower, guildID, memberID string) (*MemberRecord, error) {
	row := q.QueryRowContext(ctx, `SELECT guild_id, member_id, inviter_id, invite_code, joined_at, created_at, left_at, is_left, is_fake, fake_reason, unknown_reason, username, user_tag
		FROM invited_members WHERE guild_id = ? AND member_id = ?`, guildID, memberID)

	var record MemberRecord
	var joinedAt string
	var createdAt string
	var leftAt sql.NullString
	var isLeft int
	var isFake int
	if err := row.Scan(&record.GuildID, &record.MemberID, &record.InviterID, &record.InviteCode, &joinedAt, &createdAt, &leftAt, &isLeft, &isFake,
		&record.FakeReason, &record.UnknownReason, &record.Username, &record.UserTag); err != nil {
		return nil, err
	}
	record.JoinedAt, _ = time.Parse(time.RFC3339Nano, joinedAt)
	record.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	record.IsLeft = isLeft == 1
	record.IsFake = isFake == 1
	if leftAt.Valid {
		t, _ := time.Parse(time.RFC3339Nano, leftAt.String)
		record.LeftAt = &t
	}
	return &record, nil
}

func ensureInviterTx(ctx context.Context, tx *sql.Tx, guildID, userID string) error {
	if userID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO inviters (guild_id, user_id, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(guild_id, user_id) DO NOTHING`, guildID, userID, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func updateInviterStatsTx(ctx context.Context, tx *sql.Tx, guildID, userID string, totalDelta, activeDelta, leftDelta, fakeDelta, regularDelta, activeFakeDelta int64) error {
	if userID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE inviters SET
		total_invites = MAX(total_invites + ?, 0),
		active_invites = MAX(active_invites + ?, 0),
		left_invites = MAX(left_invites + ?, 0),
		fake_invites = MAX(fake_invites + ?, 0),
		regular_invites = MAX(regular_invites + ?, 0),
		active_fake_invites = MAX(active_fake_invites + ?, 0),
		updated_at = ?
		WHERE guild_id = ? AND user_id = ?`,
		totalDelta, activeDelta, leftDelta, fakeDelta, regularDelta, activeFakeDelta, time.Now().UTC().Format(time.RFC3339Nano), guildID, userID,
	)
	return err
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func boolInt64(v bool) int64 {
	if v {
		return 1
	}
	return 0
}

func sortLeaderboard(entries []LeaderboardEntry, cfg LeaderboardConfig) {
	less := func(i, j int) bool {
		if entries[i].Score == entries[j].Score {
			return strings.Compare(entries[i].UserID, entries[j].UserID) < 0
		}
		if cfg.SortDescending {
			return entries[i].Score > entries[j].Score
		}
		return entries[i].Score < entries[j].Score
	}
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if !less(i, j) {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
}

func formatStorageError(err error) error {
	return fmt.Errorf("storage error: %w", err)
}
