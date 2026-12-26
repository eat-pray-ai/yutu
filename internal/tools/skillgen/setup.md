<!-- Keep in sync with README.md Prerequisites and Installation sections. -->

# Yutu Setup Guide

Before using any yutu skill, you need to install `yutu` and configure YouTube API credentials.

## Prerequisites

An account on [Google Cloud Platform](https://console.cloud.google.com/) is required.

### Interactive setup (recommended)

Run the setup wizard to configure your GCP project and OAuth credentials (uses [`gcloud` CLI](https://cloud.google.com/sdk/docs/install) if installed, or walks you through the Google Cloud Console):

```bash
yutu auth setup        # configure GCP project, enable YouTube APIs, and save client_secret.json
yutu auth login        # sign in with OAuth (or run `yutu auth setup --login`)
```

### Manual setup (Google Cloud Console)

1. **Create a GCP Project** and enable these APIs under `APIs & Services -> Enable APIs and services`:
   - [YouTube Data API v3](https://console.cloud.google.com/apis/api/youtube.googleapis.com/overview) (Required)
   - [YouTube Analytics API](https://console.cloud.google.com/apis/api/youtubeanalytics.googleapis.com/overview) (Optional)
   - [YouTube Reporting API](https://console.cloud.google.com/apis/api/youtubereporting.googleapis.com/overview) (Optional)

2. **Create OAuth credentials** in **Google Auth Platform**:
   - Go to [Overview](https://console.cloud.google.com/auth/overview) -> **Get started** -> set App name & email -> Audience: **External** -> **Create**
   - Go to [Audience](https://console.cloud.google.com/auth/audience) -> add your Google account under **Test users**
   - Go to [Clients](https://console.cloud.google.com/auth/clients) -> **Create client** -> select **Desktop app** -> **Create**
   - Download the credential JSON and save it to `~/.config/yutu/client_secret.json`

3. **Authenticate**:

   ```bash
   yutu auth login
   ```

   A browser window will open for you to grant YouTube access. After granting permission, a token is saved to `~/.config/yutu/youtube.token.json`.

## Installation

Install `yutu` using one of these methods:

```bash
# Node.js (all platforms)
npm i -g @eat-pray-ai/yutu

# macOS
brew install yutu

# Linux / macOS (shell script)
curl -sSfL https://yutu.ifor.dev/install.sh | bash

# Windows
winget install yutu
```

### Other platforms

Download a prebuilt binary from the [releases page](https://github.com/eat-pray-ai/yutu/releases/latest) and place it in your PATH.

## MCP Server

After installation and authentication, setup one or more AI Agents (`claude`, `opencode`, `pi`, `codex`, `agy`) using `yutu mcp setup --agents`. Client/token flags accept Path/Base64/JSON; omitted flags use the corresponding environment variable or default file path. Prefer file paths rather than copying inline secrets into Agent settings.

```bash
yutu mcp setup -a claude,opencode,pi,codex \
  -c /absolute/path/to/client_secret.json \
  -t /absolute/path/to/youtube.token.json
```

## Skills

```bash
npx skills add eat-pray-ai/yutu --skill youtube-automation
```

## Environment Variables

| Variable         | Description                                        | Default                             |
| ---------------- | -------------------------------------------------- | ----------------------------------- |
| `YUTU_CLIENT`    | Path, Base64, or JSON of OAuth client secret       | `~/.config/yutu/client_secret.json` |
| `YUTU_TOKEN`     | Path, Base64, JSON, or access token of OAuth token | `~/.config/yutu/youtube.token.json` |
| `YUTU_ROOT`      | Root directory for file resolution                 | Current working directory           |
| `YUTU_LOG_LEVEL` | Log level: `DEBUG`, `INFO`, `WARN`, `ERROR`        | `INFO`                              |

For more details, see the [README](https://github.com/eat-pray-ai/yutu#readme).
