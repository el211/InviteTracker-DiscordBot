package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

const (
	commandInvites           = "invites"
	commandInviteLeaderboard = "inviteleaderboard"
	commandInviteBonus       = "invitebonus"
	commandInviteRecache     = "inviterecache"
	commandInviteConfigView  = "inviteconfigview"
)

func commandDefinitions() []*discordgo.ApplicationCommand {
	return []*discordgo.ApplicationCommand{
		{
			Name:        commandInvites,
			Description: "View invite stats for yourself or another member",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Member to inspect",
				},
			},
		},
		{
			Name:        commandInviteLeaderboard,
			Description: "Show the invite leaderboard",
		},
		{
			Name:        commandInviteBonus,
			Description: "Add or remove bonus invites",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "action",
					Description: "Bonus action",
					Required:    true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "add", Value: "add"},
						{Name: "remove", Value: "remove"},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Target user",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionInteger,
					Name:        "amount",
					Description: "Amount of bonus invites",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "reason",
					Description: "Reason for the bonus adjustment",
				},
			},
		},
		{
			Name:        commandInviteRecache,
			Description: "Refresh the invite cache safely",
		},
		{
			Name:        commandInviteConfigView,
			Description: "Show the important runtime config values",
		},
	}
}

func (b *Bot) registerCommands() error {
	for _, cmd := range commandDefinitions() {
		created, err := b.session.ApplicationCommandCreate(b.appID, b.cfg.GuildID, cmd)
		if err != nil {
			return err
		}
		b.registeredCommands = append(b.registeredCommands, created)
	}
	return nil
}

func (b *Bot) unregisterCommands() {
	for _, cmd := range b.registeredCommands {
		if err := b.session.ApplicationCommandDelete(b.appID, b.cfg.GuildID, cmd.ID); err != nil {
			b.logger.Printf("command cleanup failed %s: %v", cmd.Name, err)
		}
	}
}

func (b *Bot) handleInteractionCreate(s *discordgo.Session, event *discordgo.InteractionCreate) {
	switch event.Type {
	case discordgo.InteractionApplicationCommand:
		b.handleSlashCommand(event)
	case discordgo.InteractionMessageComponent:
		b.handleComponent(event)
	}
}

func (b *Bot) handleSlashCommand(event *discordgo.InteractionCreate) {
	switch event.ApplicationCommandData().Name {
	case commandInvites:
		b.handleInvitesCommand(context.Background(), event)
	case commandInviteLeaderboard:
		b.handleLeaderboardCommand(context.Background(), event, 0)
	case commandInviteBonus:
		b.handleBonusCommand(context.Background(), event)
	case commandInviteRecache:
		b.handleRecacheCommand(context.Background(), event)
	case commandInviteConfigView:
		b.handleConfigViewCommand(event)
	default:
		b.respondError(event.Interaction, fmt.Errorf("unknown command"), true)
	}
}

func (b *Bot) handleComponent(event *discordgo.InteractionCreate) {
	data := event.MessageComponentData()
	if !strings.HasPrefix(data.CustomID, "inviteleaderboard:") {
		return
	}
	page, err := strconv.Atoi(strings.TrimPrefix(data.CustomID, "inviteleaderboard:"))
	if err != nil || page < 0 {
		b.respondError(event.Interaction, fmt.Errorf("invalid leaderboard page"), true)
		return
	}
	b.handleLeaderboardCommand(context.Background(), event, page)
}

func (b *Bot) handleInvitesCommand(ctx context.Context, event *discordgo.InteractionCreate) {
	targetID := event.Member.User.ID
	if option := event.ApplicationCommandData().GetOption("user"); option != nil {
		if user := option.UserValue(b.session); user != nil {
			targetID = user.ID
		}
	}

	stats, err := b.storage.GetInviteStats(ctx, b.cfg.GuildID, targetID)
	if err != nil {
		b.respondError(event.Interaction, err, true)
		return
	}
	stats.EffectiveScore = ComputeEffectiveScore(*stats, b.cfg.Leaderboard)

	member, _ := b.session.GuildMember(b.cfg.GuildID, targetID)
	embed := inviteStatsEmbed(b.cfg, stats, member)
	if err := b.respondEmbed(event.Interaction, embed, false); err != nil {
		b.logger.Printf("invites command respond failed: %v", err)
	}
}

func inviteStatsEmbed(cfg *Config, stats *InviteStats, member *discordgo.Member) *discordgo.MessageEmbed {
	title := "Invite Stats"
	if member != nil {
		title = "Invite Stats • " + userDisplayName(member, stats.UserID)
	}
	embed := &discordgo.MessageEmbed{
		Title: title,
		Color: cfg.Embed.PrimaryColor,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Total", Value: fmt.Sprintf("%d", stats.TotalInvites), Inline: true},
			{Name: "Active", Value: fmt.Sprintf("%d", stats.ActiveInvites), Inline: true},
			{Name: "Left", Value: fmt.Sprintf("%d", stats.LeftInvites), Inline: true},
			{Name: "Fake", Value: fmt.Sprintf("%d", stats.FakeInvites), Inline: true},
			{Name: "Regular", Value: fmt.Sprintf("%d", stats.RegularInvites), Inline: true},
			{Name: "Bonus", Value: fmt.Sprintf("%d", stats.BonusInvites), Inline: true},
			{Name: "Effective Score", Value: fmt.Sprintf("%d", stats.EffectiveScore), Inline: false},
		},
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	if member != nil && member.User != nil {
		embed.Description = member.Mention()
		embed.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: member.AvatarURL("256")}
		embed.Footer = &discordgo.MessageEmbedFooter{Text: formatUserTag(member.User)}
	}
	return embed
}

func (b *Bot) handleLeaderboardCommand(ctx context.Context, event *discordgo.InteractionCreate, page int) {
	entries, total, err := b.storage.GetLeaderboard(ctx, b.cfg.GuildID, b.cfg.Leaderboard, page, b.cfg.Leaderboard.PageSize)
	if err != nil {
		b.respondError(event.Interaction, err, true)
		return
	}

	description := "No invite data yet."
	if len(entries) > 0 {
		lines := make([]string, 0, len(entries))
		startRank := page*b.cfg.Leaderboard.PageSize + 1
		for i, entry := range entries {
			lines = append(lines, fmt.Sprintf("`#%d` %s • score `%d` • regular `%d` • bonus `%d`",
				startRank+i, mentionUser(entry.UserID), entry.Score, entry.Stats.RegularInvites, entry.Stats.BonusInvites))
		}
		description = strings.Join(lines, "\n")
	}

	totalPages := 1
	if total > 0 {
		totalPages = (total + b.cfg.Leaderboard.PageSize - 1) / b.cfg.Leaderboard.PageSize
	}
	embed := &discordgo.MessageEmbed{
		Title:       "Invite Leaderboard",
		Description: description,
		Color:       b.cfg.Embed.PrimaryColor,
		Footer:      &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Page %d/%d • mode=%s", page+1, totalPages, b.cfg.Leaderboard.Mode)},
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
	}

	if err := b.respondEmbedWithComponents(event.Interaction, embed, leaderboardComponents(page, totalPages), false); err != nil {
		b.logger.Printf("leaderboard response failed: %v", err)
	}
}

func leaderboardComponents(page, totalPages int) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Previous",
					Style:    discordgo.SecondaryButton,
					CustomID: fmt.Sprintf("inviteleaderboard:%d", maxInt(page-1, 0)),
					Disabled: page <= 0,
				},
				discordgo.Button{
					Label:    "Next",
					Style:    discordgo.PrimaryButton,
					CustomID: fmt.Sprintf("inviteleaderboard:%d", minInt(page+1, maxInt(totalPages-1, 0))),
					Disabled: page >= totalPages-1,
				},
			},
		},
	}
}

func (b *Bot) handleBonusCommand(ctx context.Context, event *discordgo.InteractionCreate) {
	if !b.isAdminInteraction(event) {
		b.respondError(event.Interaction, fmt.Errorf("admin permission required"), true)
		return
	}
	if !b.checkCooldown(event.Member.User.ID) {
		b.respondError(event.Interaction, fmt.Errorf("admin cooldown active"), true)
		return
	}

	data := event.ApplicationCommandData()
	action := data.GetOption("action").StringValue()
	target := data.GetOption("user").UserValue(b.session)
	amount := data.GetOption("amount").IntValue()
	reason := "manual bonus adjustment"
	if option := data.GetOption("reason"); option != nil {
		reason = option.StringValue()
	}

	adj := BonusAdjustment{
		GuildID:   b.cfg.GuildID,
		UserID:    target.ID,
		Amount:    amount,
		Reason:    reason,
		ActorID:   event.Member.User.ID,
		CreatedAt: time.Now().UTC(),
	}

	var err error
	switch action {
	case "add":
		err = b.storage.AddBonusInvites(ctx, adj)
	case "remove":
		err = b.storage.RemoveBonusInvites(ctx, adj)
	default:
		err = fmt.Errorf("unknown bonus action")
	}
	if err != nil {
		b.respondError(event.Interaction, err, true)
		return
	}

	stats, err := b.storage.GetInviteStats(ctx, b.cfg.GuildID, target.ID)
	if err != nil {
		b.respondError(event.Interaction, err, true)
		return
	}
	stats.EffectiveScore = ComputeEffectiveScore(*stats, b.cfg.Leaderboard)

	embed := &discordgo.MessageEmbed{
		Title:       "Bonus Invites Updated",
		Description: fmt.Sprintf("%s `%s` %d bonus invites for %s", mentionUser(event.Member.User.ID), action, amount, mentionUser(target.ID)),
		Color:       b.cfg.Embed.SuccessColor,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Reason", Value: reason, Inline: false},
			{Name: "New Bonus Total", Value: fmt.Sprintf("%d", stats.BonusInvites), Inline: true},
			{Name: "Effective Score", Value: fmt.Sprintf("%d", stats.EffectiveScore), Inline: true},
		},
	}
	if err := b.respondEmbed(event.Interaction, embed, true); err != nil {
		b.logger.Printf("bonus response failed: %v", err)
	}
}

func (b *Bot) handleRecacheCommand(ctx context.Context, event *discordgo.InteractionCreate) {
	if !b.isAdminInteraction(event) {
		b.respondError(event.Interaction, fmt.Errorf("admin permission required"), true)
		return
	}
	if !b.checkCooldown(event.Member.User.ID) {
		b.respondError(event.Interaction, fmt.Errorf("admin cooldown active"), true)
		return
	}
	entries, err := b.inviteService.RefreshCache(ctx, b.cfg.GuildID)
	if err != nil {
		b.respondError(event.Interaction, err, true)
		return
	}
	embed := &discordgo.MessageEmbed{
		Title:       "Invite Cache Refreshed",
		Description: fmt.Sprintf("Cached `%d` invites.", len(entries)),
		Color:       b.cfg.Embed.SuccessColor,
	}
	if err := b.respondEmbed(event.Interaction, embed, true); err != nil {
		b.logger.Printf("recache response failed: %v", err)
	}
}

func (b *Bot) handleConfigViewCommand(event *discordgo.InteractionCreate) {
	if !b.isAdminInteraction(event) {
		b.respondError(event.Interaction, fmt.Errorf("admin permission required"), true)
		return
	}

	embed := &discordgo.MessageEmbed{
		Title: "Runtime Config",
		Color: b.cfg.Embed.WarningColor,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Guild ID", Value: b.cfg.GuildID, Inline: false},
			{Name: "Ranking Mode", Value: b.cfg.Leaderboard.Mode, Inline: true},
			{Name: "Count Leaves", Value: fmt.Sprintf("%v", b.cfg.Leaderboard.CountLeaves), Inline: true},
			{Name: "Count Fake", Value: fmt.Sprintf("%v", b.cfg.Leaderboard.CountFake), Inline: true},
			{Name: "Min Account Age", Value: b.cfg.FakeDetection.MinimumAccountAge.Duration.String(), Inline: true},
			{Name: "Quick Leave", Value: b.cfg.FakeDetection.QuickLeaveThreshold.Duration.String(), Inline: true},
			{Name: "Cache State", Value: b.inviteService.DescribeCacheState(), Inline: false},
		},
	}
	if err := b.respondEmbed(event.Interaction, embed, true); err != nil {
		b.logger.Printf("configview response failed: %v", err)
	}
}

func (b *Bot) respondError(interaction *discordgo.Interaction, err error, ephemeral bool) {
	b.logger.Printf("command error: %v", err)
	embed := &discordgo.MessageEmbed{
		Title:       "Error",
		Description: err.Error(),
		Color:       b.cfg.Embed.ErrorColor,
	}
	if respondErr := b.respondEmbed(interaction, embed, ephemeral); respondErr != nil {
		log.Printf("failed to send error response: %v", respondErr)
	}
}

func (b *Bot) respondEmbed(interaction *discordgo.Interaction, embed *discordgo.MessageEmbed, ephemeral bool) error {
	return b.respondEmbedWithComponents(interaction, embed, nil, ephemeral)
}

func (b *Bot) respondEmbedWithComponents(interaction *discordgo.Interaction, embed *discordgo.MessageEmbed, components []discordgo.MessageComponent, ephemeral bool) error {
	responseType := discordgo.InteractionResponseChannelMessageWithSource
	if interaction.Type == discordgo.InteractionMessageComponent {
		responseType = discordgo.InteractionResponseUpdateMessage
	}
	data := &discordgo.InteractionResponseData{
		Embeds:     []*discordgo.MessageEmbed{embed},
		Components: components,
	}
	if ephemeral && interaction.Type != discordgo.InteractionMessageComponent {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	return b.session.InteractionRespond(interaction, &discordgo.InteractionResponse{
		Type: responseType,
		Data: data,
	})
}
