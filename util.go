package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

func userDisplayName(member *discordgo.Member, fallback string) string {
	if member != nil {
		if name := member.DisplayName(); name != "" {
			return name
		}
		if member.User != nil && member.User.Username != "" {
			return member.User.Username
		}
	}
	return fallback
}

func formatUserTag(user *discordgo.User) string {
	if user == nil {
		return ""
	}
	if user.Discriminator != "" && user.Discriminator != "0" {
		return fmt.Sprintf("%s#%s", user.Username, user.Discriminator)
	}
	return user.Username
}

func formatDiscordTime(t time.Time) string {
	if t.IsZero() {
		return "n/a"
	}
	return t.Format(time.RFC1123)
}

func mentionUser(userID string) string {
	if userID == "" {
		return "Unknown"
	}
	return "<@" + userID + ">"
}

func joinReasons(reasons []string) string {
	if len(reasons) == 0 {
		return ""
	}
	return strings.Join(reasons, "; ")
}

func hasRole(member *discordgo.Member, roleIDs []string) bool {
	if member == nil {
		return false
	}
	roleSet := make(map[string]struct{}, len(member.Roles))
	for _, roleID := range member.Roles {
		roleSet[roleID] = struct{}{}
	}
	for _, roleID := range roleIDs {
		if _, ok := roleSet[roleID]; ok {
			return true
		}
	}
	return false
}

func replaceWelcomePlaceholders(template, memberMention, inviterMention string) string {
	out := strings.ReplaceAll(template, "{member}", memberMention)
	out = strings.ReplaceAll(out, "{inviter}", inviterMention)
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
