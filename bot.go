package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
)

type Bot struct {
	cfg                *Config
	session            *discordgo.Session
	storage            Storage
	inviteService      *InviteService
	rewardService      *RewardService
	logger             *log.Logger
	appID              string
	registeredCommands []*discordgo.ApplicationCommand

	cooldownMu   sync.Mutex
	adminActions map[string]time.Time
}

func NewBot(cfg *Config, storage Storage, logger *log.Logger) (*Bot, error) {
	token := os.Getenv("DISCORD_TOKEN")
	appID := os.Getenv("APP_ID")
	if token == "" || appID == "" {
		return nil, errEnvMissing
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMembers | discordgo.IntentsGuildInvites

	detector := NewFakeDetector(cfg.FakeDetection, storage)
	inviteService := NewInviteService(session, storage, detector, logger)

	bot := &Bot{
		cfg:           cfg,
		session:       session,
		storage:       storage,
		inviteService: inviteService,
		logger:        logger,
		appID:         appID,
		adminActions:  make(map[string]time.Time),
	}
	bot.rewardService = NewRewardService(cfg.Rewards, storage, logger)
	return bot, nil
}

func (b *Bot) Start(ctx context.Context) error {
	b.session.AddHandler(b.handleReady)
	b.session.AddHandler(b.handleGuildMemberAdd)
	b.session.AddHandler(b.handleGuildMemberRemove)
	b.session.AddHandler(b.handleInviteCreate)
	b.session.AddHandler(b.handleInviteDelete)
	b.session.AddHandler(b.handleInteractionCreate)

	if err := b.session.Open(); err != nil {
		return err
	}
	if err := b.registerCommands(); err != nil {
		_ = b.session.Close()
		return err
	}

	b.logger.Printf("bot started guild=%s", b.cfg.GuildID)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-ctx.Done():
	case <-stop:
	}
	return b.Shutdown(context.Background())
}

func (b *Bot) Shutdown(ctx context.Context) error {
	_ = ctx
	b.unregisterCommands()
	if err := b.session.Close(); err != nil {
		return err
	}
	b.logger.Printf("bot stopped")
	return nil
}

func (b *Bot) isAdminInteraction(event *discordgo.InteractionCreate) bool {
	if event.Member == nil {
		return false
	}
	if hasRole(event.Member, b.cfg.AdminRoleIDs) {
		return true
	}
	return event.Member.Permissions&discordgo.PermissionManageGuild != 0
}

func (b *Bot) checkCooldown(userID string) bool {
	b.cooldownMu.Lock()
	defer b.cooldownMu.Unlock()

	last, ok := b.adminActions[userID]
	if ok && time.Since(last) < b.cfg.AdminCooldown.Duration {
		return false
	}
	b.adminActions[userID] = time.Now()
	return true
}

func (b *Bot) sendLogEmbed(ctx context.Context, title, description string, color int) {
	_ = ctx
	if b.cfg.LoggingChannelID == "" {
		return
	}
	_, err := b.session.ChannelMessageSendEmbed(b.cfg.LoggingChannelID, &discordgo.MessageEmbed{
		Title:       title,
		Description: description,
		Color:       color,
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		b.logger.Printf("log channel send failed: %v", err)
	}
}

func (b *Bot) sendWelcome(ctx context.Context, record *MemberRecord) {
	_ = ctx
	if b.cfg.WelcomeChannelID == "" || record == nil {
		return
	}
	content := replaceWelcomePlaceholders(b.cfg.WelcomeMessage, mentionUser(record.MemberID), mentionUser(record.InviterID))
	if _, err := b.session.ChannelMessageSend(b.cfg.WelcomeChannelID, content); err != nil {
		b.logger.Printf("welcome send failed: %v", err)
	}
}
