# ReVanced Releases → Telegram Channel Bot

Watches [j-hc/revanced-magisk-module](https://github.com/j-hc/revanced-magisk-module/releases) for new releases, keeps only the `.apk` files (skips Magisk `.zip` modules) and posts them to your Telegram channel.

One static Go binary. APKs stream straight from GitHub to Telegram: nothing is written to disk.

> The original Python version lives on the [`legacy`](../../tree/legacy) branch.

## Stack

| Component | Tech |
|-----------|------|
| Telegram client | [gotd/td](https://github.com/gotd/td) (MTProto, so no 50 MB Bot API limit) |
| HTTP | `net/http`, streaming |
| Config | flags + env + `.env` ([caarlos0/env](https://github.com/caarlos0/env), [godotenv](https://github.com/joho/godotenv)) |
| Logging | `log/slog` |
| Runtime | Docker Compose on distroless, or the bare binary |

## How it works

```
every POLL_INTERVAL:
  latest release ─▶ new tag? ─▶ up to NUM_WORKERS at once:
                                  GitHub download ──stream──▶ Telegram upload
```

- **State** lives in `data/state.json` (`last_tag`, plus the APKs already posted for a release in progress). It is written atomically and survives restarts.
- A failed APK is retried on the next poll; APKs already posted are not posted again. The tag is saved only once every APK of the release is posted.
- A download that stalls for 120 s is aborted, and so is a truncated one, so a broken APK is never posted.
- The bot signs in once and keeps its session in `data/session.json` (mode 0600).
- `SIGINT` / `SIGTERM` stop it cleanly.

## Setup

### 1. Get credentials

| What | Where |
|------|-------|
| `API_ID` + `API_HASH` | [my.telegram.org](https://my.telegram.org) |
| `BOT_TOKEN` | [@BotFather](https://t.me/BotFather) |
| `CHANNEL_ID` | Numeric channel ID, e.g. `-1001234567890` (the bot must be an **admin**) |
| `GITHUB_TOKEN` *(optional)* | [GitHub PAT](https://github.com/settings/tokens) with `public_repo` scope |

### 2. Configure

```bash
cp .env.example .env
# edit .env
```

### 3a. Run with Docker Compose

```bash
docker compose pull
docker compose up -d
docker compose logs -f
```

The image (`ghcr.io/biohazard786/revanced-uploader`, amd64 + arm64) is built by GitHub Actions on every push to `main`. Don't build it on a small VPS: compiling needs a few GB of RAM, and a 1 GB instance runs out of memory. To build locally anyway: `docker build -t ghcr.io/biohazard786/revanced-uploader:latest .`

State and session live in `./data`. The container runs as root so it can write there without a `chown`, with every capability dropped, `no-new-privileges` and a read-only root filesystem. The files are root-owned on the host: use `sudo` to edit or delete them.

### 3b. Run the binary

Requires Go 1.27+.

```bash
go build -trimpath -ldflags="-s -w" -o revanced-bot ./cmd/revanced-bot
./revanced-bot                 # reads ./.env if present
./revanced-bot --help
```

As a systemd service (`/etc/systemd/system/revanced-bot.service`):

```ini
[Unit]
Description=ReVanced Telegram uploader
After=network-online.target
Wants=network-online.target

[Service]
User=revanced
WorkingDirectory=/opt/revanced-bot
ExecStart=/opt/revanced-bot/revanced-bot --env-file /opt/revanced-bot/.env
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

## Configuration

Precedence: **flag > environment > `.env` > default**. Empty values count as unset.

| Variable | Flag | Required | Default | Description |
|----------|------|----------|---------|-------------|
| `API_ID` | — | ✅ | — | Telegram API ID |
| `API_HASH` | — | ✅ | — | Telegram API hash |
| `BOT_TOKEN` | — | ✅ | — | Bot token from BotFather |
| `CHANNEL_ID` | `--channel-id` | ✅ | — | Numeric channel ID (`-100…`) |
| `GITHUB_TOKEN` | — | ❌ | — | GitHub PAT (raises rate limit to 5k/hr) |
| `GITHUB_REPO` | `--github-repo` | ❌ | `j-hc/revanced-magisk-module` | Repository to watch |
| `POLL_INTERVAL` | `--poll-interval` | ❌ | `600` | Seconds between checks |
| `NUM_WORKERS` | `--num-workers` | ❌ | `2` | Concurrent uploads |
| `STATE_FILE` | `--state-file` | ❌ | `data/state.json` | Upload state |
| `SESSION_FILE` | `--session-file` | ❌ | `data/session.json` | Telegram session |
| `LOG_LEVEL` | `--log-level` | ❌ | `info` | `debug`, `info`, `warn`, `error` |
| `LAST_TAG` | `--last-tag` | ❌ | — | Treat this release as already posted, but only when the state is empty (see below) |

Also: `--env-file` (default `.env`; a missing default file is fine, a missing explicit one is an error) and `--version`.

**Lost the state?** Start once with the tag of the last release in the channel (it is in every caption, e.g. `Tag: 20221113`):
`./revanced-bot --last-tag 20221113`. The bot then posts only newer releases. The flag is ignored once state exists, so leaving `LAST_TAG` set is harmless.

Secrets have no flags on purpose: command-line arguments are visible to other users through `ps`.

## Development

```bash
go test -race ./...
go vet ./...
```

## License

MIT
