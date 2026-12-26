![Yutu](./assets/yutu.svg)

# `yutu`

[![Static Badge](https://img.shields.io/badge/gitmoji-%F0%9F%98%BF%F0%9F%90%B0%F0%9F%90%A7%E2%9D%A4%EF%B8%8F%E2%80%8D%F0%9F%A9%B9-love?style=flat-square&labelColor=%23EDD1CC&color=%23FF919F)](https://gitmoji.dev)
[![GitHub License](https://img.shields.io/github/license/eat-pray-ai/yutu?style=flat-square)](https://github.com/eat-pray-ai/yutu?tab=Apache-2.0-1-ov-file)
[![Go Reference](https://pkg.go.dev/badge/github.com/eat-pray-ai/yutu?style=flat-square)](https://pkg.go.dev/github.com/eat-pray-ai/yutu)
[![Go Coverage](https://github.com/eat-pray-ai/yutu/wiki/coverage.svg)](https://raw.githack.com/wiki/eat-pray-ai/yutu/coverage.html)

[![GitHub Repo stars](https://img.shields.io/github/stars/eat-pray-ai/yutu?style=flat-square&logo=github)](https://github.com/eat-pray-ai/yutu/stargazers)
[![GitHub Downloads](https://img.shields.io/github/downloads/eat-pray-ai/yutu/total?style=flat-square)](https://github.com/eat-pray-ai/yutu/releases/latest)
[![GitHub Actions build Status](https://img.shields.io/github/actions/workflow/status/eat-pray-ai/yutu/publish.yml?style=flat-square&logo=githubactions)](https://github.com/eat-pray-ai/yutu/actions/workflows/publish.yml)
[![GitHub Actions CodeQL Status](https://img.shields.io/github/actions/workflow/status/eat-pray-ai/yutu/codeql.yml?style=flat-square&logo=githubactions&label=CodeQL)](https://github.com/eat-pray-ai/yutu/actions/workflows/codeql.yml)
[![GitHub Actions test Status](https://img.shields.io/github/actions/workflow/status/eat-pray-ai/yutu/test.yml?style=flat-square&logo=githubactions&label=test)](https://github.com/eat-pray-ai/yutu/actions/workflows/test.yml)
[![LINUX DO](./assets/linuxdo_flat-square.svg)](https://linux.do/tag/2234-tag/2234)

[![GitHub Release](https://img.shields.io/github/v/release/eat-pray-ai/yutu?sort=semver&style=flat-square&logo=go)](https://github.com/eat-pray-ai/yutu/releases/latest)
[![Homebrew Formula Version](https://img.shields.io/homebrew/v/yutu?style=flat-square&logo=homebrew)](https://formulae.brew.sh/formula/yutu)
[![WinGet Package Version](https://img.shields.io/winget/v/eat-pray-ai.yutu?style=flat-square&label=%F0%9F%93%A6%20winget)](https://winstall.app/apps/eat-pray-ai.yutu)
[![npm Version](https://img.shields.io/npm/v/%40eat-pray-ai/yutu?style=flat-square&logo=npm)](https://www.npmjs.com/package/@eat-pray-ai/yutu)

<!-- [![YouTube CLI, MCP server, Skill and Agent - AI-powered toolkit that grows YouTube channel on autopilot | Product
Hunt](https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1138118&theme=light)](https://www.producthunt.com/products/yutu?embed=true&utm_source=badge-featured&utm_medium=badge&utm_campaign=badge-youtube-cli-mcp-server-skill-and-agent) -->

`yutu` is a CLI, MCP server, and AI Agent to automate YouTube workflows — from uploading and optimizing videos to managing comments, playlists, and channel branding — and provides a skill for AI Agents, so you can get more views, higher click-through rates, and stronger audience engagement with less manual effort. [中文文档](./README_zh.md)

[![mcp demo](./assets/mcp-demo.gif)](https://asciinema.org/a/wXIHU4ciFBAKrHfaFNkMoIs12)

## Table of Contents

- [Prerequisites](#prerequisites)
- [Installation](#installation)
- [Agent](#agent)
- [MCP Server](#mcp-server)
- [Skills](#skills)
- [Usage](#usage)
- [Features](#features)
- [Sponsor](#sponsor)
- [Contributing](#contributing)

## Prerequisites

An account on [Google Cloud Platform](https://console.cloud.google.com/) is required.

### Interactive setup (recommended)

Run the setup wizard to configure your GCP project and OAuth credentials (uses [`gcloud` CLI](https://cloud.google.com/sdk/docs/install) if installed, or walks you through the Google Cloud Console):

```shell
❯ yutu auth setup        # configure GCP project, enable YouTube APIs, and save client_secret.json
❯ yutu auth login        # sign in with OAuth (or run `yutu auth setup --login`)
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
   - Download the credential JSON and save it to `~/.config/yutu/client_secret.json`, it should look like

   ```json
   {
     "installed": {
       "client_id": "11181119.apps.googleusercontent.com",
       "project_id": "yutu-11181119",
       "auth_uri": "https://accounts.google.com/o/oauth2/auth",
       "token_uri": "https://oauth2.googleapis.com/token",
       "auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
       "client_secret": "XXXXXXXXXXXXXXXX",
       "redirect_uris": ["http://localhost"]
     }
   }
   ```

3. **Authenticate**:

   ```shell
   ❯ yutu auth login
   ```

   A browser window will open for you to grant YouTube access. After granting permission, a token is saved to `~/.config/yutu/youtube.token.json`.

   ```json
   {
     "access_token": "ya29.XXXXXXXXX",
     "token_type": "Bearer",
     "refresh_token": "1//XXXXXXXXXX",
     "expiry": "2024-05-26T18:49:56.1911165+08:00",
     "expires_in": 3599
   }
   ```

By default, `yutu` reads `client_secret.json` and `youtube.token.json` from `~/.config/yutu`; `--client/-c` and `--token/-t` flags are available only in `auth` and `mcp setup` subcommands. To modify the default in all subcommands, set these environment variables.

### Global Environment Variables

| Variable         | Description                                        | Default                             |
| ---------------- | -------------------------------------------------- | ----------------------------------- |
| `YUTU_CLIENT`    | Path, Base64, or JSON of OAuth client secret       | `~/.config/yutu/client_secret.json` |
| `YUTU_TOKEN`     | Path, Base64, JSON, or access token of OAuth token | `~/.config/yutu/youtube.token.json` |
| `YUTU_ROOT`      | Root directory for file resolution                 | Current working directory           |
| `YUTU_LOG_LEVEL` | Log level: `DEBUG`, `INFO`, `WARN`, `ERROR`        | `INFO`                              |

## Installation

If you're using an AI Agent, copy and paste the following prompt to finish the installation:

```plaintext
Install and configure yutu by following https://yutu.ifor.dev/setup.md
```

You can download `yutu` from [releases page](https://github.com/eat-pray-ai/yutu/releases/latest) directly, or use the following methods as you prefer.

<details>
<summary>GitHub Actions</summary>

There are two actions available for yutu, one is for general purpose and the other is for uploading video to YouTube. Refer to [youtube-action](https://github.com/eat-pray-ai/youtube-action) and [youtube-uploader](https://github.com/eat-pray-ai/youtube-uploader) for more information.

</details>

<details>
<summary>Node.js</summary>

```shell
❯ npm i -g @eat-pray-ai/yutu
```

</details>

<details>
<summary>Docker</summary>

```shell
# GitHub Container Registry (GHCR)
❯ docker pull ghcr.io/eat-pray-ai/yutu:latest
# or Docker Hub
❯ docker pull eatprayai/yutu:latest

❯ docker run --rm ghcr.io/eat-pray-ai/yutu:latest
# make sure client_secret.json is in the current directory (or mount ~/.config/yutu)
❯ docker run --rm -it -u $(id -u):$(id -g) -v $(pwd):/app -e YUTU_CLIENT=/app/client_secret.json -e YUTU_TOKEN=/app/youtube.token.json -p 8216:8216 ghcr.io/eat-pray-ai/yutu:latest
```

</details>

<details>
<summary>Gopher</summary>

```shell
❯ go install github.com/eat-pray-ai/yutu@latest

# with optional OpenAI / Anthropic / Web UI support
❯ go install -tags openai,anthropic,webui github.com/eat-pray-ai/yutu@latest
```

</details>

<details>
<summary>Linux</summary>

```shell
❯ curl -sSfL https://yutu.ifor.dev/install.sh | bash
```

</details>

<details>
<summary>macOS</summary>

Install `yutu` using [Homebrew🍺](https://brew.sh/)(recommended), or run the shell script.

```shell
❯ brew install yutu

# or
❯ curl -sSfL https://yutu.ifor.dev/install.sh | bash
```

</details>

<details>
<summary>Windows</summary>

```shell
❯ winget install yutu
```

</details>

<details>
<summary>Verifying Installation</summary>

Verify the integrity and provenance of `yutu` using its associated cryptographically signed attestations.

```shell
# Docker
❯ gh attestation verify oci://ghcr.io/eat-pray-ai/yutu:latest --repo eat-pray-ai/yutu
❯ gh attestation verify oci://docker.io/eatprayai/yutu:latest --repo eat-pray-ai/yutu

# Linux and macOS(if installed using shell script)
❯ gh attestation verify $(which yutu) --repo eat-pray-ai/yutu

# Windows
❯ gh attestation verify $(where.exe yutu.exe) --repo eat-pray-ai/yutu
```

</details>

## Agent

`yutu` provides an Agent mode (Miffy) to automate YouTube workflows. The Agent can retrieve, create, update, and delete YouTube content, with built-in YouTube growth strategy and SEO expertise.

> [!NOTE]
> Default builds include Gemini with console and web modes. `openai`, `anthropic`, and `webui` are gated behind optional build tags:
>
> ```shell
> ❯ go install -tags openai,anthropic,webui github.com/eat-pray-ai/yutu@latest
> ❯ go build -tags openai,anthropic,webui
> ```

```shell
# Gemini-compatible (default)
❯ yutu agent --provider google --model gemini-4-hydrogen --apiKey "YOUR_KEY"
❯ yutu agent --provider google --model gemini-4-carbon --apiKey "YOUR_KEY" --baseUrl "https://custom.endpoint.com"

# OpenAI-compatible (requires -tags openai)
❯ yutu agent --provider openai --model gpt-6-astra --apiKey "YOUR_KEY"
❯ yutu agent --provider openai --model deepseek-flash --apiKey "YOUR_KEY" --baseUrl "https://api.deepseek.com"

# Anthropic-compatible (requires -tags anthropic)
❯ yutu agent --provider anthropic --model claude-fable-5-2 --apiKey "YOUR_KEY"
❯ yutu agent --provider anthropic --model claude-opus-5-5 --apiKey "YOUR_KEY" --baseUrl "https://custom.endpoint.com"

# Web mode with sub-launchers (webui requires -tags webui)
❯ yutu agent --args "web api a2a" --apiKey "YOUR_KEY"

# Show available launcher args
❯ yutu agent --args ""
```

### Agent Flags

| Flag                | Description                                     | Default                                    |
| ------------------- | ----------------------------------------------- | ------------------------------------------ |
| `-a, --args`        | Launcher arguments as a single string           | `console`                                  |
| `-p, --provider`    | LLM provider: `google`, `openai` or `anthropic` | `google`                                   |
| `-m, --model`       | Model name                                      | `gemini-4-hydrogen`                        |
| `-k, --apiKey`      | API key for the model provider                  |                                            |
| `-u, --baseUrl`     | Base URL for the model provider's API endpoint  |                                            |
| `-i, --instruction` | Override the built-in Agent instruction         | [INSTRUCTION.md](pkg/agent/INSTRUCTION.md) |

## MCP Server

Before using `yutu` as an MCP server, make sure `yutu` is installed(see [Installation](#installation) section), and you have a valid `client_secret.json` and `youtube.token.json` files(refer to [Prerequisites](#prerequisites) section).

Setup yutu MCP for one or more selected AI Agents:

```shell
❯ yutu mcp setup --agents claude,opencode,pi,codex \
  --client /absolute/path/to/client_secret.json \
  --token /absolute/path/to/youtube.token.json
```

`--agents` is required. Client/token flags accept Path/Base64/JSON; omitted flags use the corresponding environment variable or default file path. Relative paths are converted to absolute paths. Prefer file paths to avoid copying inline secrets into Agent settings.

## Skills

`yutu` provides a unified [skill](https://opencode.ai/docs/skills) that extends AI Agents with YouTube domain knowledge, common workflows, and SEO best practices — covering videos, playlists, comments, channels, captions, subscriptions, and more.

```shell
❯ npx skills add eat-pray-ai/yutu --skill youtube-automation
```

See [skills/youtube-automation/SKILL.md](skills/youtube-automation/SKILL.md) for the full list of supported operations.

## Usage

```shell
❯ yutu
yutu is a CLI, MCP server, and AI Agent that automates your YouTube workflows from the terminal or any AI Agent.

Environment variables:
  YUTU_CLIENT      Path/Base64/JSON of OAuth client secret (default: ~/.config/yutu/client_secret.json)
  YUTU_TOKEN       Path/Base64/JSON/access token of OAuth token (default: ~/.config/yutu/youtube.token.json)
  YUTU_ROOT        Root directory for file resolution (default: current working directory)
  YUTU_LOG_LEVEL   Log level: DEBUG, INFO, WARN, ERROR (default: INFO)

Usage:
  yutu [flags]
  yutu [command]

Available Commands:
  abuseReport            Manage YouTube abuse reports
  activity               Manage YouTube activities
  agent                  Start an Agent to automate YouTube workflows
  auth                   Authenticate with YouTube APIs
  caption                Manage YouTube video captions
  channel                Manage YouTube channels
  channelBanner          Manage YouTube channel banners
  channelSection         Manage YouTube channel sections
  comment                Manage YouTube comments
  commentThread          Manage YouTube comment threads
  completion             Generate the autocompletion script for the specified shell
  help                   Help about any command
  i18nLanguage           Manage YouTube i18n languages
  i18nRegion             Manage YouTube i18n regions
  liveBroadcast          Manage YouTube live broadcasts
  liveChatBan            Manage YouTube live chat bans
  liveChatMessage        Manage YouTube live chat messages
  liveChatModerator      Manage YouTube live chat moderators
  liveStream             Manage YouTube live streams
  mcp                    Start MCP server
  member                 Manage YouTube channel members
  membershipsLevel       Manage YouTube membership levels
  playlist               Manage YouTube playlists
  playlistImage          Manage YouTube playlist images
  playlistItem           Manage YouTube playlist items
  search                 Manage YouTube search
  subscription           Manage YouTube subscriptions
  superChatEvent         Manage YouTube Super Chat events
  thirdPartyLink         Manage YouTube third-party links
  thumbnail              Manage YouTube video thumbnails
  version                Show the version of yutu
  video                  Manage YouTube videos
  videoAbuseReportReason Manage YouTube video abuse report reasons
  videoCategory          Manage YouTube video categories
  videoTrainability      Manage YouTube video trainability
  watermark              Manage YouTube watermarks

Flags:
  -h, --help   help for yutu

Use "yutu [command] --help" for more information about a command.
```

## Features

Please refer to [FEATURES.md](docs/FEATURES.md) for more information.

## Sponsor

If `yutu` saves you time, a [⭐ star](https://github.com/eat-pray-ai/yutu) on GitHub goes a long way and helps others discover the project.

You can also support its development with a donation (Alipay / WeChat) at [yutu.ifor.dev](https://yutu.ifor.dev/#donate). Thank you! 💖

## Contributing

Please refer to [CONTRIBUTING.md](docs/CONTRIBUTING.md) for more information.
