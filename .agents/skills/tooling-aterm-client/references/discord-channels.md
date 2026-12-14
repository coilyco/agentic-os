# The Discord channel list

**The daemon lists the text channels of the user's Discord servers for `#` completion, through the user's own connector**, so no token or connector address reaches a client (COI-4811, the daemon half of COI-4508). Code: `aterm/discord_channels.go`.

## The frame

* **Feature** - `discord-channels` in `welcome`, only when the host has a usable connector file.
* **Request** - `{type: "discord_channels", id}`.
* **Reply** - `{type: "discord_channels", id, channels: [{id, name, server, url}]}`. `name` has no `#`, `server` is the server's display name, and `url` is `https://discord.com/channels/<server id>/<channel id>`. Servers come by name, then channels by their position in the server.
* **Order** - replies can pass each other, so match on `id`.
* **Gate** - the same as `transcript`: a remote device needs its passkey, since channel names are private.
* **Refusals** - an `error` frame with the request `id` and a `reason`: `passkey_required`, `not_configured`, or `unavailable` when the connector did not answer and nothing is held.

## What counts as a channel

Text channels and announcement channels. Voice channels, categories, forums and threads are left out. Names are other people's words: cut to 100 characters with control characters removed, and drawn as text.

## Freshness

A whole list is reused for 5 minutes. A read that missed a server, or that the connector marked as cut short, is served but not reused, and an earlier whole list is served in its place when there is one.

## Turning it on

Write `~/.config/aterm/discord.json` and restart the daemon. `--discord-config` or `ATERM_DISCORD_CONFIG` names another file, and `off` reads none. The connector offers two tools, `list_current-user-guild` and `list_guild-channel`, and answers with a JSON list, bare or as `result` beside a `coverage`.

```json
{
  "url": "https://mcp.example.test/mcp",
  "authorization_command": ["sh", "-c", "printf 'Bearer %s' \"$(cat ~/.discord-connector-key)\""],
  "servers": ["123456789012345678"]
}
```

* **Sign-in, one of** - `authorization_command`, which prints the whole `Authorization` value, so no file holds the key. `headers`, where `${NAME}` reads the daemon's environment. Or `command`, `args`, `env` and `cwd` for a stdio bridge that signs in itself. A connector that needs none takes only `url`.
* **servers** - the server ids that count. Leave it out for every server the connector sees.
* **Failure** - a file that does not parse, or a `servers` entry that is not all digits, turns the feature off and says
  why in the daemon log.
