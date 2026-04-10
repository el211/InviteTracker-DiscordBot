package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	GuildID           string              `yaml:"guild_id"`
	LoggingChannelID  string              `yaml:"logging_channel_id"`
	WelcomeChannelID  string              `yaml:"welcome_channel_id"`
	DatabasePath      string              `yaml:"database_path"`
	RankingMode       string              `yaml:"ranking_mode"`
	AdminRoleIDs      []string            `yaml:"admin_role_ids"`
	Embed             EmbedConfig         `yaml:"embed"`
	FakeDetection     FakeDetectionConfig `yaml:"fake_detection"`
	Leaderboard       LeaderboardConfig   `yaml:"leaderboard"`
	Rewards           RewardsConfig       `yaml:"rewards"`
	AdminCooldown     Duration            `yaml:"admin_cooldown"`
	WelcomeMessage    string              `yaml:"welcome_message"`
	UnknownJoinReason string              `yaml:"unknown_join_reason"`
}

type EmbedConfig struct {
	PrimaryColor int `yaml:"primary_color"`
	SuccessColor int `yaml:"success_color"`
	WarningColor int `yaml:"warning_color"`
	ErrorColor   int `yaml:"error_color"`
}

type FakeDetectionConfig struct {
	MinimumAccountAge      Duration `yaml:"minimum_account_age"`
	QuickLeaveThreshold    Duration `yaml:"quick_leave_threshold"`
	CheckDefaultAvatar     bool     `yaml:"check_default_avatar"`
	CheckSuspiciousPattern bool     `yaml:"check_suspicious_pattern"`
	BurstJoinWindow        Duration `yaml:"burst_join_window"`
	BurstJoinThreshold     int      `yaml:"burst_join_threshold"`
}

type LeaderboardConfig struct {
	PageSize        int    `yaml:"page_size"`
	Mode            string `yaml:"mode"`
	CountLeaves     bool   `yaml:"count_leaves"`
	CountFake       bool   `yaml:"count_fake"`
	IncludeBonus    bool   `yaml:"include_bonus"`
	SortDescending  bool   `yaml:"sort_descending"`
	DisplayTopLimit int    `yaml:"display_top_limit"`
}

type RewardsConfig struct {
	Milestones []MilestoneConfig `yaml:"milestones"`
}

type MilestoneConfig struct {
	Key          string `yaml:"key"`
	Threshold    int64  `yaml:"threshold"`
	RoleID       string `yaml:"role_id"`
	BonusInvites int64  `yaml:"bonus_invites"`
	LogMessage   string `yaml:"log_message"`
}

type Duration struct {
	time.Duration
}

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		if parsed, err := time.ParseDuration(value.Value); err == nil {
			d.Duration = parsed
			return nil
		}
		if days, err := strconv.Atoi(value.Value); err == nil {
			d.Duration = time.Duration(days) * 24 * time.Hour
			return nil
		}
	}
	return fmt.Errorf("invalid duration value %q", value.Value)
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := defaultConfig()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	if envGuild := os.Getenv("GUILD_ID"); envGuild != "" {
		cfg.GuildID = envGuild
	}

	if cfg.GuildID == "" {
		return nil, errors.New("guild_id must be set in config or GUILD_ID env var")
	}
	if cfg.DatabasePath == "" {
		cfg.DatabasePath = "invite_tracker.db"
	}
	if cfg.Leaderboard.PageSize <= 0 {
		cfg.Leaderboard.PageSize = 10
	}
	if cfg.Leaderboard.DisplayTopLimit <= 0 {
		cfg.Leaderboard.DisplayTopLimit = 100
	}
	if cfg.UnknownJoinReason == "" {
		cfg.UnknownJoinReason = "unable to determine invite with confidence"
	}
	if cfg.RankingMode == "" {
		cfg.RankingMode = cfg.Leaderboard.Mode
	}
	if cfg.Leaderboard.Mode == "" {
		cfg.Leaderboard.Mode = "effective"
	}

	return &cfg, nil
}

func defaultConfig() Config {
	return Config{
		DatabasePath:      "invite_tracker.db",
		RankingMode:       "effective",
		AdminCooldown:     Duration{Duration: 5 * time.Second},
		WelcomeMessage:    "{member} joined. Invited by {inviter}.",
		UnknownJoinReason: "unable to determine invite with confidence",
		Embed: EmbedConfig{
			PrimaryColor: 0x5865F2,
			SuccessColor: 0x57F287,
			WarningColor: 0xFEE75C,
			ErrorColor:   0xED4245,
		},
		FakeDetection: FakeDetectionConfig{
			MinimumAccountAge:      Duration{Duration: 72 * time.Hour},
			QuickLeaveThreshold:    Duration{Duration: 30 * time.Minute},
			CheckDefaultAvatar:     true,
			CheckSuspiciousPattern: true,
			BurstJoinWindow:        Duration{Duration: 10 * time.Minute},
			BurstJoinThreshold:     3,
		},
		Leaderboard: LeaderboardConfig{
			PageSize:        10,
			Mode:            "effective",
			CountLeaves:     true,
			CountFake:       false,
			IncludeBonus:    true,
			SortDescending:  true,
			DisplayTopLimit: 100,
		},
		Rewards: RewardsConfig{
			Milestones: []MilestoneConfig{
				{Key: "5-invites", Threshold: 5, BonusInvites: 0},
				{Key: "10-invites", Threshold: 10, BonusInvites: 1},
				{Key: "25-invites", Threshold: 25, BonusInvites: 3},
				{Key: "50-invites", Threshold: 50, BonusInvites: 5},
			},
		},
	}
}
