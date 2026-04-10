package main

import "time"

type InviteCacheEntry struct {
	Code        string
	InviterID   string
	InviterName string
	Uses        int
	Temporary   bool
	MaxUses     int
	ChannelID   string
	CreatedAt   time.Time
}

type MemberJoinContext struct {
	GuildID       string
	MemberID      string
	Username      string
	UserTag       string
	InviterID     string
	InviteCode    string
	JoinedAt      time.Time
	CreatedAt     time.Time
	IsFake        bool
	FakeReason    string
	UnknownReason string
}

type MemberRecord struct {
	GuildID       string
	MemberID      string
	InviterID     string
	InviteCode    string
	JoinedAt      time.Time
	CreatedAt     time.Time
	LeftAt        *time.Time
	IsLeft        bool
	IsFake        bool
	FakeReason    string
	UnknownReason string
	Username      string
	UserTag       string
}

type InviteStats struct {
	GuildID           string
	UserID            string
	TotalInvites      int64
	ActiveInvites     int64
	LeftInvites       int64
	FakeInvites       int64
	RegularInvites    int64
	BonusInvites      int64
	ActiveFakeInvites int64
	EffectiveScore    int64
}

type BonusAdjustment struct {
	GuildID   string
	UserID    string
	Amount    int64
	Reason    string
	ActorID   string
	CreatedAt time.Time
}

type LeaderboardEntry struct {
	UserID      string
	Stats       InviteStats
	Score       int64
	DisplayName string
}

type MilestoneAward struct {
	GuildID      string
	UserID       string
	MilestoneKey string
	Threshold    int64
	AwardedAt    time.Time
}

type JoinResolution struct {
	InviterID     string
	InviteCode    string
	UnknownReason string
	Confidence    string
}

type FakeEvaluation struct {
	IsFake  bool
	Reasons []string
}
