# Invite Tracker Bot

Production-clean Discord invite tracker bot in Go using DiscordGo and SQLite.

## Features

- Tracks guild invite usage with an in-memory cache plus persisted cache snapshots.
- Resolves joins by comparing invite use deltas and safely falls back to unknown attribution when ambiguous.
- Tracks leaves and adjusts active and left invite counts.
- Flags likely fake invites using configurable rules.
- Rewards milestone thresholds with optional bonus invites, role rewards, and log messages.
- Exposes slash commands for personal stats, target stats, leaderboard, bonus adjustments, recache, and config debug.
- Uses SQLite behind a storage abstraction so another backend can be added later.

## Project Layout

- `main.go`: process entrypoint
- `config.go`: YAML config loading and defaults
- `bot.go`: Discord session lifecycle and common bot helpers
- `commands.go`: slash command registration and interaction handlers
- `handlers.go`: join/leave/invite event handlers
- `inviteservice.go`: cache refresh and invite resolution logic
- `fakedetection.go`: configurable fake detection rules
- `rewards.go`: milestone reward processing
- `leaderboard.go`: configurable scoring logic
- `storage.go`: SQLite schema and persistence
- `models.go`: internal models
- `util.go`: shared helpers

## Requirements

- Go 1.22+
- A Discord application and bot token
- The local DiscordGo fork at `C:\Users\PC\Downloads\discordgo-fork-master\discordgo-fork-master`

The project uses a local `replace` directive in `go.mod` to point at that fork.

## Environment Variables

- `DISCORD_TOKEN`
- `APP_ID`
- `GUILD_ID`

## Config

Edit `config.yml`:

- `guild_id`
- `logging_channel_id`
- `welcome_channel_id`
- `database_path`
- `fake_detection`
- `leaderboard`
- `rewards`
- `admin_role_ids`

## Required Intents

Enable:

- `SERVER MEMBERS INTENT`

Gateway intents used:

- `Guilds`
- `GuildMembers`
- `GuildInvites`

## Required Permissions

- `View Channels`
- `Send Messages`
- `Embed Links`
- `Use Slash Commands`
- `Manage Roles` if using role milestone rewards

The bot also needs to be able to read invite data in the target guild.

## Setup

1. Create a Discord application and bot.
2. Enable the required intents.
3. Invite the bot to your server.
4. Fill in `config.yml`.
5. Set environment variables.
6. Run the bot.

```powershell
$env:DISCORD_TOKEN="your-token"
$env:APP_ID="your-app-id"
$env:GUILD_ID="your-guild-id"
go run .
```

## Slash Commands

- `/invites`
- `/invites user:@member`
- `/inviteleaderboard`
- `/invitebonus action:add|remove user:@member amount:<int> reason:<text>`
- `/inviterecache`
- `/inviteconfigview`

Admin/debug commands respond ephemerally.

## How Invite Tracking Works

On startup and when invite state changes, the bot refreshes a cache of guild invites.

When a member joins:

1. The bot fetches current invites.
2. It compares current uses to the cached snapshot.
3. If exactly one invite clearly changed, that invite is used for attribution.
4. If the result is ambiguous, missing, or looks like a vanity URL/deleted invite case, the join is stored as unknown.
5. The cache is refreshed again after processing the join.

When a member leaves:

1. The bot marks the invited member as left.
2. The inviter's active and left counters are updated.
3. If the member left within the configured quick-leave window, the invite is flagged as fake.

## Fake Detection

Rules supported:

- Minimum Discord account age
- Quick-leave detection on member leave
- Default avatar check
- Suspicious burst-join pattern detection per inviter

## Milestones

Milestones are configured in `config.yml` and are awarded once per inviter.

Each milestone can:

- Add bonus invites
- Add a Discord role
- Emit a log message

## Limitations and Edge Cases

- Vanity URL joins cannot always be attributed.
- Deleted invites and simultaneous invite changes can make attribution ambiguous.
- Rejoins reuse the stored inviter mapping instead of counting as brand-new invite credit.
- Temporary invites are cached, but Discord can still make attribution uncertain.
- If the cache is not ready yet, joins are stored as unknown instead of guessed.

## Local Development

```powershell
go build ./...
go test ./...
```
