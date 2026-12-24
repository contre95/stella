<img src="./public/logo.png" alt="Stella" width="140" align="right" />

# Stella

A self-hosted spaced-repetition web app. The scheduling engine is a faithful port of [Mnemosyne](https://github.com/mnemosyne-proj/mnemosyne)'s SM2 algorithm, rewritten in Go and wrapped in a small HTMX + Tailwind web UI.

## Install

Images are published to the GitHub Container Registry:

```bash
podman pull ghcr.io/contre95/stella:beta   # newest release
```

Image with each corresponding version are published in [GitHub packages](https://github.com/contre95/stella/pkgs/container/stella)

There is deliberately no `latest` tag — pin a version, or track `beta`.

| Tag       | What it is                         |
| --------- | ---------------------------------- |
| `vX.Y.Z`  | An exact release, immutable        |
| `beta`    | Newest release — the tag to follow |
| `nightly` | `main` as of 02:00 UTC             |

## Build

```bash
# Container image
IMAGE_TAG=stella podman build -t stella .
```

`IMAGE_TAG` is baked in as an env var and is what the UI shows as its version (see `src/features/hosting/server.go`); it falls back to `dev` when unset.

## Run locally

With [devenv](https://devenv.sh) + Nix:

```bash
devenv up   # Go + Tailwind CLI provided, CSS rebuilt on shell entry, runs the server
```

Otherwise:

```bash
# Web UI on :8858 (MCP, when enabled, is served at /mcp)
go run ./src
```

Configuration lives in `config.yaml` (see `config.example.yaml`); the path is overridable via `STELLA_CONFIG_PATH`.

`public/css/app.css` is a generated file (Tailwind, compiled from `styles/input.css`) and a compiled copy is committed so this works out of the box. If you edit styles or template class names, see `CONTRIBUTING.md` for rebuilding it (or just use devenv, which does it automatically).

## Users & login

Stella runs in one of two modes, controlled by `auth.enabled`:

- `enabled: false` (default) — single-user, no login. All data belongs to one built-in local account. Anyone who can reach the web UI can use it — put it behind a trusted network (Tailscale, localhost, VPN) if you expose it. This is meant lonely self-hoster that are the only users of their services while their friends/wife uses all kind of SaaS. 
- `enabled: true` — multi-user. Login goes through any OpenID Connect provider (Keycloak, Authentik, Pocket ID, ...) configured under `auth.oidc`, and each user gets their own decks, cards, and review history. Register `<publicURL>/auth/callback` as the redirect URI at the provider. This mode is for self-hosted who want to share and provide a seemless experience to friends and family.

In both modes, `/mcp` and device sync require an API token from `/settings/tokens`, limited to the scopes you pick, sent as `Authorization: Bearer <token>`. See [docs/mcp.md](docs/mcp.md).
