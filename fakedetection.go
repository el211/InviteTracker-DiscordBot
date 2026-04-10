package main

import (
	"context"
	"time"

	"github.com/bwmarrin/discordgo"
)

type FakeDetector struct {
	config  FakeDetectionConfig
	storage Storage
}

func NewFakeDetector(cfg FakeDetectionConfig, storage Storage) *FakeDetector {
	return &FakeDetector{config: cfg, storage: storage}
}

func (d *FakeDetector) EvaluateOnJoin(ctx context.Context, guildID, inviterID string, member *discordgo.Member) (FakeEvaluation, error) {
	var reasons []string

	if member != nil && member.User != nil {
		if createdAt, err := discordgo.SnowflakeTimestamp(member.User.ID); err == nil {
			accountAge := time.Since(createdAt)
			if d.config.MinimumAccountAge.Duration > 0 && accountAge < d.config.MinimumAccountAge.Duration {
				reasons = append(reasons, "account age below minimum threshold")
			}
		}
		if d.config.CheckDefaultAvatar && member.User.Avatar == "" {
			reasons = append(reasons, "default profile avatar")
		}
	}

	if d.config.CheckSuspiciousPattern && inviterID != "" && d.config.BurstJoinThreshold > 0 {
		count, err := d.storage.CountRecentInviterJoins(ctx, guildID, inviterID, time.Now().Add(-d.config.BurstJoinWindow.Duration))
		if err != nil {
			return FakeEvaluation{}, err
		}
		if count >= d.config.BurstJoinThreshold {
			reasons = append(reasons, "suspicious burst join pattern")
		}
	}

	return FakeEvaluation{
		IsFake:  len(reasons) > 0,
		Reasons: reasons,
	}, nil
}
