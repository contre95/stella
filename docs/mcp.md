---
title: "MCP server"
description: "Let Claude or any MCP client create and manage your decks."
weight: 70
toc: true
draft: false
---

Stella can expose a [Model Context Protocol](https://modelcontextprotocol.io) server, so an AI
assistant can create decks and cards for you, tag and group them, and edit or move existing
cards.

```yaml
mcp:
  enabled: true
```

The endpoint is `<your Stella URL>/mcp` (StreamableHTTP transport), on the same port as the
web UI.

## Authentication

`/mcp` always needs an API token, in single-user and multi-user mode alike. Create one in
`/settings/tokens` and send it as `Authorization: Bearer <token>`. For example, with Claude
Code:

```bash
claude mcp add --transport http stella https://stella.example.com/mcp \
  --header "Authorization: Bearer <token>"
```

Stella is not an OAuth server, so clients that only support OAuth sign-in can't connect.

## Scopes

A token can do only what its scopes allow. No scope implies another, and the client is
offered only the tools its token covers.

| Scope | Tools |
| --- | --- |
| `cards:read` | `list_recent_cards`, `get_card_image` |
| `cards:write` | `create_card`, `create_cards`, `edit_card`, `move_card`, `set_deck_reverse` |
| `cards:delete` | `delete_card` |
| `decks:read` | `list_decks`, `list_groups`, `list_tags`, `get_group_skill` |
| `decks:write` | `create_deck`, `rename_deck`, `set_deck_group`, `create_group`, `rename_group`, `set_group_skill`, `create_tag`, `rename_tag`, `tag_deck`, `untag_deck` |
| `decks:delete` | `delete_deck`, `delete_group`, `delete_tag` |

The [device sync](device-sync.md) API uses the same tokens: `cards:read` to download and
`cards:write` to upload.

## Tools

Media fields on `create_card` and `edit_card` take http(s) URLs only; Stella downloads the
files into its own media store.

## Group skills

Each group can carry its own skill: Markdown instructions on how cards in its decks should be
written. Edit it under **Card skill** on the group page, or with `set_group_skill`. Agents read
it with `get_group_skill`, passing the deck they are about to write to, and the card tools tell
them to do so. It is included in group export and import.

## Agent skill

The repo ships agent skills under
[`skills/`](https://github.com/contre95/stella/tree/main/skills):

- [`stella-cards`](https://github.com/contre95/stella/blob/main/skills/stella-cards/SKILL.md) —
  the main skill: the [card format](cards.md) and every tool in detail, so an agent can write
  well-formatted cards without trial and error.
- [`stella-japanese-decks`](https://github.com/contre95/stella/blob/main/skills/stella-japanese-decks/SKILL.md) —
  conventions for Japanese decks (colour code, furigana, `{tts:ja}`, card archetypes).
- [`stella-vocabulary-decks`](https://github.com/contre95/stella/blob/main/skills/stella-vocabulary-decks/SKILL.md) —
  conventions for Spanish vocabulary decks.

Install them into your agent (for Claude Code, copy the folders into `~/.claude/skills/`).
