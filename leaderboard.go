package main

func ComputeEffectiveScore(stats InviteStats, cfg LeaderboardConfig) int64 {
	var base int64

	switch cfg.Mode {
	case "total":
		base = stats.TotalInvites
	case "active":
		base = stats.ActiveInvites
	case "regular":
		base = stats.RegularInvites
	default:
		if cfg.CountLeaves {
			if cfg.CountFake {
				base = stats.TotalInvites
			} else {
				base = stats.RegularInvites
			}
		} else {
			if cfg.CountFake {
				base = stats.ActiveInvites
			} else {
				base = stats.ActiveInvites - stats.ActiveFakeInvites
			}
		}
	}

	if cfg.IncludeBonus {
		base += stats.BonusInvites
	}
	return base
}
