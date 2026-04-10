package main

import (
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestResolveJoinSingleDelta(t *testing.T) {
	service := &InviteService{
		cacheReady: true,
		cache: map[string]InviteCacheEntry{
			"abc": {Code: "abc", Uses: 1, InviterID: "1"},
			"def": {Code: "def", Uses: 2, InviterID: "2"},
		},
	}

	result := service.resolveJoin([]*discordgo.Invite{
		{Code: "abc", Uses: 2, Inviter: &discordgo.User{ID: "1"}},
		{Code: "def", Uses: 2, Inviter: &discordgo.User{ID: "2"}},
	})

	if result.InviterID != "1" || result.InviteCode != "abc" {
		t.Fatalf("unexpected resolution: %+v", result)
	}
}

func TestResolveJoinAmbiguous(t *testing.T) {
	service := &InviteService{
		cacheReady: true,
		cache: map[string]InviteCacheEntry{
			"abc": {Code: "abc", Uses: 1, InviterID: "1"},
			"def": {Code: "def", Uses: 2, InviterID: "2"},
		},
	}

	result := service.resolveJoin([]*discordgo.Invite{
		{Code: "abc", Uses: 2, Inviter: &discordgo.User{ID: "1"}},
		{Code: "def", Uses: 3, Inviter: &discordgo.User{ID: "2"}},
	})

	if result.InviterID != "" || result.Confidence != "ambiguous" {
		t.Fatalf("unexpected resolution: %+v", result)
	}
}
