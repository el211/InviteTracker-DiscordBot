package main

import (
	"context"
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
)

func (b *Bot) handleReady(s *discordgo.Session, _ *discordgo.Ready) {
	if _, err := b.inviteService.RefreshCache(context.Background(), b.cfg.GuildID); err != nil {
		b.logger.Printf("initial cache refresh failed: %v", err)
		return
	}
	b.logger.Printf("initial invite cache ready")
}

func (b *Bot) handleGuildMemberAdd(s *discordgo.Session, event *discordgo.GuildMemberAdd) {
	if event.Member == nil || event.Member.GuildID != b.cfg.GuildID || event.Member.User == nil || event.Member.User.Bot {
		return
	}
	ctx := context.Background()
	record, resolution, err := b.inviteService.HandleJoin(ctx, b.cfg.GuildID, event.Member)
	if err != nil {
		b.logger.Printf("join handling failed member=%s err=%v", event.Member.User.ID, err)
		b.sendLogEmbed(ctx, "Join Error", err.Error(), b.cfg.Embed.ErrorColor)
		return
	}

	message := fmt.Sprintf("%s joined.", mentionUser(record.MemberID))
	if record.InviterID != "" {
		message += " Inviter: " + mentionUser(record.InviterID)
	} else {
		message += " Inviter: unknown."
	}
	if record.InviteCode != "" {
		message += " Code: `" + record.InviteCode + "`."
	}
	if record.IsFake {
		message += " Flagged fake: " + record.FakeReason + "."
	}
	if resolution.UnknownReason != "" {
		message += " Reason: " + resolution.UnknownReason + "."
	}

	b.logger.Printf("join detected member=%s inviter=%s invite=%s fake=%v", record.MemberID, record.InviterID, record.InviteCode, record.IsFake)
	b.sendLogEmbed(ctx, "Member Joined", message, b.cfg.Embed.SuccessColor)
	b.sendWelcome(ctx, record)

	if record.InviterID != "" {
		stats, err := b.storage.GetInviteStats(ctx, b.cfg.GuildID, record.InviterID)
		if err != nil {
			b.logger.Printf("stats fetch after join failed inviter=%s err=%v", record.InviterID, err)
			return
		}
		stats.EffectiveScore = ComputeEffectiveScore(*stats, b.cfg.Leaderboard)
		if err := b.rewardService.CheckAndAward(ctx, b, record.InviterID, *stats); err != nil {
			b.logger.Printf("milestone check failed inviter=%s err=%v", record.InviterID, err)
		}
	}
}

func (b *Bot) handleGuildMemberRemove(s *discordgo.Session, event *discordgo.GuildMemberRemove) {
	if event.Member == nil || event.Member.GuildID != b.cfg.GuildID || event.Member.User == nil || event.Member.User.Bot {
		return
	}
	ctx := context.Background()
	record, newlyFake, err := b.inviteService.HandleLeave(ctx, b.cfg.GuildID, event.Member.User.ID, time.Now().UTC(), b.cfg.FakeDetection.QuickLeaveThreshold.Duration)
	if err != nil {
		b.logger.Printf("leave handling failed member=%s err=%v", event.Member.User.ID, err)
		return
	}
	if record == nil {
		b.logger.Printf("leave tracked member=%s inviter=unknown no prior record", event.Member.User.ID)
		return
	}

	message := fmt.Sprintf("%s left. Inviter: %s.", mentionUser(record.MemberID), mentionUser(record.InviterID))
	if newlyFake {
		message += " Marked fake due to quick leave."
		b.sendLogEmbed(ctx, "Fake Invite Flagged", message, b.cfg.Embed.WarningColor)
	}
	b.logger.Printf("leave tracked member=%s inviter=%s fake=%v", record.MemberID, record.InviterID, record.IsFake)
	b.sendLogEmbed(ctx, "Member Left", message, b.cfg.Embed.WarningColor)
}

func (b *Bot) handleInviteCreate(s *discordgo.Session, event *discordgo.InviteCreate) {
	if event == nil || event.GuildID != b.cfg.GuildID {
		return
	}
	if _, err := b.inviteService.RefreshCache(context.Background(), b.cfg.GuildID); err != nil {
		b.logger.Printf("cache refresh after invite create failed: %v", err)
	}
}

func (b *Bot) handleInviteDelete(s *discordgo.Session, event *discordgo.InviteDelete) {
	if event == nil || event.GuildID != b.cfg.GuildID {
		return
	}
	if _, err := b.inviteService.RefreshCache(context.Background(), b.cfg.GuildID); err != nil {
		b.logger.Printf("cache refresh after invite delete failed: %v", err)
	}
}
