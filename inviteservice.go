package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

type InviteService struct {
	session      *discordgo.Session
	storage      Storage
	fakeDetector *FakeDetector
	logger       *log.Logger

	mu         sync.RWMutex
	cacheReady bool
	cache      map[string]InviteCacheEntry
}

func NewInviteService(session *discordgo.Session, storage Storage, detector *FakeDetector, logger *log.Logger) *InviteService {
	return &InviteService{
		session:      session,
		storage:      storage,
		fakeDetector: detector,
		logger:       logger,
		cache:        make(map[string]InviteCacheEntry),
	}
}

func (s *InviteService) RefreshCache(ctx context.Context, guildID string) ([]InviteCacheEntry, error) {
	invites, err := s.session.GuildInvites(guildID)
	if err != nil {
		return nil, err
	}
	entries := make([]InviteCacheEntry, 0, len(invites))
	cache := make(map[string]InviteCacheEntry, len(invites))
	for _, invite := range invites {
		entry := inviteToCacheEntry(invite)
		entries = append(entries, entry)
		cache[entry.Code] = entry
	}

	s.mu.Lock()
	s.cache = cache
	s.cacheReady = true
	s.mu.Unlock()

	if err := s.storage.ReplaceInviteCache(ctx, guildID, entries); err != nil {
		return nil, formatStorageError(err)
	}
	s.logger.Printf("cache refreshed invites=%d", len(entries))
	return entries, nil
}

func (s *InviteService) HandleJoin(ctx context.Context, guildID string, member *discordgo.Member) (*MemberRecord, *JoinResolution, error) {
	currentInvites, err := s.session.GuildInvites(guildID)
	if err != nil {
		return nil, nil, err
	}

	resolution := s.resolveJoin(currentInvites)
	fakeEval := FakeEvaluation{}
	if member != nil && resolution.InviterID != "" {
		fakeEval, err = s.fakeDetector.EvaluateOnJoin(ctx, guildID, resolution.InviterID, member)
		if err != nil {
			return nil, nil, err
		}
	}

	createdAt := time.Now().UTC()
	if member != nil && member.User != nil {
		if parsed, err := discordgo.SnowflakeTimestamp(member.User.ID); err == nil {
			createdAt = parsed.UTC()
		}
	}

	record, err := s.storage.UpsertJoin(ctx, MemberJoinContext{
		GuildID:       guildID,
		MemberID:      member.User.ID,
		Username:      member.User.Username,
		UserTag:       formatUserTag(member.User),
		InviterID:     resolution.InviterID,
		InviteCode:    resolution.InviteCode,
		JoinedAt:      time.Now().UTC(),
		CreatedAt:     createdAt,
		IsFake:        fakeEval.IsFake,
		FakeReason:    joinReasons(fakeEval.Reasons),
		UnknownReason: resolution.UnknownReason,
	})
	if err != nil {
		return nil, nil, err
	}

	if _, err := s.RefreshCache(ctx, guildID); err != nil {
		s.logger.Printf("cache refresh after join failed: %v", err)
	}
	return record, resolution, nil
}

func (s *InviteService) HandleLeave(ctx context.Context, guildID, memberID string, at time.Time, quickLeaveThreshold time.Duration) (*MemberRecord, bool, error) {
	record, newlyFake, err := s.storage.MarkLeft(ctx, guildID, memberID, at, quickLeaveThreshold)
	if err != nil {
		return nil, false, err
	}
	if record != nil {
		s.logger.Printf("leave tracked member=%s inviter=%s fake=%v", memberID, record.InviterID, record.IsFake)
	}
	return record, newlyFake, nil
}

func (s *InviteService) resolveJoin(current []*discordgo.Invite) *JoinResolution {
	s.mu.RLock()
	oldCache := cloneCache(s.cache)
	ready := s.cacheReady
	s.mu.RUnlock()

	if !ready {
		return &JoinResolution{
			UnknownReason: "invite cache not ready yet",
			Confidence:    "unknown",
		}
	}

	currentMap := make(map[string]InviteCacheEntry, len(current))
	for _, invite := range current {
		entry := inviteToCacheEntry(invite)
		currentMap[entry.Code] = entry
	}

	var matches []InviteCacheEntry
	for code, now := range currentMap {
		before, ok := oldCache[code]
		if ok && now.Uses > before.Uses {
			matches = append(matches, now)
			continue
		}
		if !ok && now.Uses > 0 {
			matches = append(matches, now)
		}
	}

	if len(matches) == 1 {
		return &JoinResolution{
			InviterID:  matches[0].InviterID,
			InviteCode: matches[0].Code,
			Confidence: "high",
		}
	}
	if len(matches) > 1 {
		return &JoinResolution{
			UnknownReason: "multiple invites changed during join event",
			Confidence:    "ambiguous",
		}
	}

	return &JoinResolution{
		UnknownReason: "no invite usage delta found; possible vanity url, deleted invite, or missing permissions",
		Confidence:    "unknown",
	}
}

func inviteToCacheEntry(invite *discordgo.Invite) InviteCacheEntry {
	entry := InviteCacheEntry{
		Code:      invite.Code,
		Uses:      invite.Uses,
		Temporary: invite.Temporary,
		MaxUses:   invite.MaxUses,
		CreatedAt: invite.CreatedAt,
	}
	if invite.Inviter != nil {
		entry.InviterID = invite.Inviter.ID
		entry.InviterName = invite.Inviter.Username
	}
	if invite.Channel != nil {
		entry.ChannelID = invite.Channel.ID
	}
	return entry
}

func cloneCache(in map[string]InviteCacheEntry) map[string]InviteCacheEntry {
	out := make(map[string]InviteCacheEntry, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (s *InviteService) DescribeCacheState() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fmt.Sprintf("ready=%v invites=%d", s.cacheReady, len(s.cache))
}
