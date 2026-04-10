package main

import (
	"context"
	"log"
	"strings"
	"time"
)

type RewardService struct {
	config  RewardsConfig
	storage Storage
	logger  *log.Logger
}

func NewRewardService(cfg RewardsConfig, storage Storage, logger *log.Logger) *RewardService {
	return &RewardService{config: cfg, storage: storage, logger: logger}
}

func (r *RewardService) CheckAndAward(ctx context.Context, bot *Bot, inviterID string, stats InviteStats) error {
	if inviterID == "" {
		return nil
	}

	awarded, err := r.storage.GetAwardedMilestones(ctx, bot.cfg.GuildID, inviterID)
	if err != nil {
		return err
	}

	for _, milestone := range r.config.Milestones {
		if awarded[milestone.Key] || stats.EffectiveScore < milestone.Threshold {
			continue
		}

		if milestone.BonusInvites > 0 {
			if err := r.storage.AddBonusInvites(ctx, BonusAdjustment{
				GuildID:   bot.cfg.GuildID,
				UserID:    inviterID,
				ActorID:   bot.appID,
				Amount:    milestone.BonusInvites,
				Reason:    "milestone reward: " + milestone.Key,
				CreatedAt: time.Now().UTC(),
			}); err != nil {
				return err
			}
			stats.BonusInvites += milestone.BonusInvites
			stats.EffectiveScore = ComputeEffectiveScore(stats, bot.cfg.Leaderboard)
		}

		if milestone.RoleID != "" {
			if err := bot.session.GuildMemberRoleAdd(bot.cfg.GuildID, inviterID, milestone.RoleID); err != nil {
				r.logger.Printf("role reward failed for user %s milestone %s: %v", inviterID, milestone.Key, err)
			}
		}

		if err := r.storage.RecordMilestoneAward(ctx, MilestoneAward{
			GuildID:      bot.cfg.GuildID,
			UserID:       inviterID,
			MilestoneKey: milestone.Key,
			Threshold:    milestone.Threshold,
			AwardedAt:    time.Now().UTC(),
		}); err != nil {
			return err
		}

		r.logger.Printf("milestone rewarded inviter=%s key=%s threshold=%d", inviterID, milestone.Key, milestone.Threshold)
		message := milestone.LogMessage
		if message == "" {
			message = "Milestone reached: " + milestone.Key
		}
		message = strings.ReplaceAll(message, "{user}", mentionUser(inviterID))
		message = strings.ReplaceAll(message, "{milestone}", milestone.Key)
		bot.sendLogEmbed(ctx, "Milestone Rewarded", message, bot.cfg.Embed.SuccessColor)
	}
	return nil
}
