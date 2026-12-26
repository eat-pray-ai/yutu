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

`yutu` 是一个用于自动化 YouTube 工作流程的 CLI、MCP 服务器和 AI Agent——从上传和优化视频到管理评论、播放列表和频道品牌——并提供面向 AI Agent 的 Skill，帮助您获得更多播放量、更高的点击率和更强的观众互动，同时大幅减少手动操作。

[![mcp demo](./assets/mcp-demo.gif)](https://asciinema.org/a/wXIHU4ciFBAKrHfaFNkMoIs12)

## 目录

- [前提条件](#前提条件)
- [安装](#安装)
- [Agent](#agent)
- [MCP 服务器](#mcp-服务器)
- [Skills](#skills)
- [使用方法](#使用方法)
- [功能特性](#功能特性)
- [赞助](#赞助)
- [贡献](#贡献)

## 前提条件

需要一个 [Google Cloud Platform](https://console.cloud.google.com/) 账户。

### 交互式配置（推荐）

运行配置向导，按提示完成项目配置与凭据保存（已安装 [`gcloud` CLI](https://cloud.google.com/sdk/docs/install) 时自动操作，未安装则引导您在 Google Cloud Console 中手动完成）：

```shell
❯ yutu auth setup        # 创建或选择 GCP 项目、启用 YouTube API 并保存 client_secret.json
❯ yutu auth login        # 登录授权（也可直接运行 yutu auth setup --login）
```

### 手动配置（Google Cloud Console）

开始之前，您需要在 [Google Cloud Platform](https://console.cloud.google.com/) 上创建一个账户来新建**项目**，并为该项目启用以下 API，位置在 `APIs & Services -> Enable APIs and services -> + ENABLE APIS AND SERVICES`:

- [YouTube Data API v3（必需）](https://console.cloud.google.com/apis/api/youtube.googleapis.com/overview)
- [YouTube Analytics API（可选）](https://console.cloud.google.com/apis/api/youtubeanalytics.googleapis.com/overview)
- [YouTube Reporting API（可选）](https://console.cloud.google.com/apis/api/youtubereporting.googleapis.com/overview)

启用 API 后，在 **Google Auth Platform** 中创建 OAuth 凭据：

- 前往 [Overview](https://console.cloud.google.com/auth/overview) -> **Get started** -> 设置应用名称与邮箱 -> Audience 选择 **External** -> **Create**
- 前往 [Audience](https://console.cloud.google.com/auth/audience) -> 在 **Test users** 中添加您的 Google 账号
- 前往 [Clients](https://console.cloud.google.com/auth/clients) -> **Create client** -> 选择 **Desktop app** -> **Create**
- 下载凭据 JSON 并保存到 `~/.config/yutu/client_secret.json`，它应该看起来像这样：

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

要验证此凭据，请运行以下命令：

```shell
❯ yutu auth login
```

浏览器窗口将打开，要求您授权访问您的 YouTube 账户。授权后，将生成一个令牌并保存到 `~/.config/yutu/youtube.token.json`。

```json
{
  "access_token": "ya29.XXXXXXXXX",
  "token_type": "Bearer",
  "refresh_token": "1//XXXXXXXXXX",
  "expiry": "2024-05-26T18:49:56.1911165+08:00",
  "expires_in": 3599
}
```

默认情况下，`yutu` 会从 `~/.config/yutu` 读取 `client_secret.json` 和 `youtube.token.json`，`--client/-c` 和 `--token/-t` 标志仅在 `auth` 和 `mcp setup` 子命令中可用。要在所有子命令中修改默认配置，请设置这些环境变量：

```shell
❯ export YUTU_CLIENT=client_secret.json
❯ export YUTU_TOKEN=youtube.token.json
# 或
❯ YUTU_CLIENT=client_secret.json YUTU_TOKEN=youtube.token.json yutu subcommand --flag value
```

### 全局环境变量

| 变量             | 描述                                       | 默认值                              |
| ---------------- | ------------------------------------------ | ----------------------------------- |
| `YUTU_CLIENT`    | OAuth 客户端密钥的路径、Base64 或 JSON     | `~/.config/yutu/client_secret.json` |
| `YUTU_TOKEN`     | OAuth 令牌的路径、Base64、JSON 或访问令牌  | `~/.config/yutu/youtube.token.json` |
| `YUTU_ROOT`      | 文件解析的根目录                           | 当前工作目录                        |
| `YUTU_LOG_LEVEL` | 日志级别：`DEBUG`、`INFO`、`WARN`、`ERROR` | `INFO`                              |

## 安装

如果您正在使用 AI Agent，可以复制以下提示词来完成安装：

```plaintext
Install and configure yutu by following https://yutu.ifor.dev/setup.md
```

您可以直接从[发布页面](https://github.com/eat-pray-ai/yutu/releases/latest)下载 `yutu`，或使用以下您喜欢的方法。

<details>
<summary>GitHub Actions</summary>

yutu 有两个可用的 GitHub Action，一个是通用 action，另一个专用于上传视频到 YouTube。更多信息请参考 [youtube-action](https://github.com/eat-pray-ai/youtube-action) 和 [youtube-uploader](https://github.com/eat-pray-ai/youtube-uploader)。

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
# 或 Docker Hub
❯ docker pull eatprayai/yutu:latest

❯ docker run --rm ghcr.io/eat-pray-ai/yutu:latest
# 确保 client_secret.json 在当前目录中（或挂载 ~/.config/yutu）
❯ docker run --rm -it -u $(id -u):$(id -g) -v $(pwd):/app -e YUTU_CLIENT=/app/client_secret.json -e YUTU_TOKEN=/app/youtube.token.json -p 8216:8216 ghcr.io/eat-pray-ai/yutu:latest
```

</details>

<details>
<summary>Gopher</summary>

```shell
❯ go install github.com/eat-pray-ai/yutu@latest

# 启用可选的 OpenAI / Anthropic / Web UI 支持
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

使用 [Homebrew🍺](https://brew.sh/) 安装 `yutu`（推荐），或运行 shell 脚本。

```shell
❯ brew install yutu

# 或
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
<summary>验证安装</summary>

使用其关联的加密签名证明来验证 `yutu` 的完整性和来源。

```shell
# Docker
❯ gh attestation verify oci://ghcr.io/eat-pray-ai/yutu:latest --repo eat-pray-ai/yutu
❯ gh attestation verify oci://docker.io/eatprayai/yutu:latest --repo eat-pray-ai/yutu

# Linux 和 macOS（如果使用 shell 脚本安装）
❯ gh attestation verify $(which yutu) --repo eat-pray-ai/yutu

# Windows
❯ gh attestation verify $(where.exe yutu.exe) --repo eat-pray-ai/yutu
```

</details>

## Agent

`yutu` 提供了 Agent 模式（Miffy）来自动化 YouTube 工作流程。该 Agent 可以检索、创建、更新和删除 YouTube 内容，内置 YouTube 增长策略和 SEO 专业知识。

> [!NOTE]
> 默认构建包含 Gemini 及 console/web 模式。`openai`、`anthropic` 和 `webui` 通过可选构建标签按需启用：
>
> ```shell
> ❯ go install -tags openai,anthropic,webui github.com/eat-pray-ai/yutu@latest
> ❯ go build -tags openai,anthropic,webui
> ```

```shell
# Gemini 兼容（默认）
❯ yutu agent --provider google --model gemini-4-hydrogen --apiKey "YOUR_KEY"
❯ yutu agent --provider google --model gemini-4-carbon --apiKey "YOUR_KEY" --baseUrl "https://custom.endpoint.com"

# OpenAI 兼容（需要 -tags openai）
❯ yutu agent --provider openai --model gpt-6-astra --apiKey "YOUR_KEY"
❯ yutu agent --provider openai --model deepseek-flash --apiKey "YOUR_KEY" --baseUrl "https://api.deepseek.com"

# Anthropic 兼容（需要 -tags anthropic）
❯ yutu agent --provider anthropic --model claude-fable-5-2 --apiKey "YOUR_KEY"
❯ yutu agent --provider anthropic --model claude-opus-5-5 --apiKey "YOUR_KEY" --baseUrl "https://custom.endpoint.com"

# Web 模式（webui 需要 -tags webui）
❯ yutu agent --args "web api a2a" --apiKey "YOUR_KEY"

# 查看可用的启动参数
❯ yutu agent --args ""
```

### Agent 参数

| 参数                | 描述                                          | 默认值                                     |
| ------------------- | --------------------------------------------- | ------------------------------------------ |
| `-a, --args`        | 启动参数（单个字符串）                        | `console`                                  |
| `-p, --provider`    | LLM 提供商：`google`、`openai` 或 `anthropic` | `google`                                   |
| `-m, --model`       | 模型名称                                      | `gemini-4-hydrogen`                        |
| `-k, --apiKey`      | 模型提供商的 API 密钥                         |                                            |
| `-u, --baseUrl`     | 模型提供商的 API 端点地址                     |                                            |
| `-i, --instruction` | 覆盖内置的 Agent 指令                         | [INSTRUCTION.md](pkg/agent/INSTRUCTION.md) |

## MCP 服务器

在将 `yutu` 用作 MCP 服务器之前，请确保已安装 `yutu`（参见[安装](#安装)部分），并且您有有效的 `client_secret.json` 和 `youtube.token.json` 文件（参考[前提条件](#前提条件)部分）。

使用以下命令为一个或多个 AI Agent 配置全局 MCP：

```shell
❯ yutu mcp setup --agents claude,opencode,pi,codex \
  --client /absolute/path/to/client_secret.json \
  --token /absolute/path/to/youtube.token.json
```

`--agents` 为必填项。客户端和令牌参数支持文件路径、Base64 或 JSON；省略时使用对应的环境变量或默认文件路径。相对路径会转换为绝对路径。建议使用文件路径，避免将内联密钥复制到 Agent 配置中。

## Skills

`yutu` 提供了一个统一的 [skill](https://opencode.ai/docs/skills)，为 AI Agent 扩展 YouTube 领域知识、常用工作流和 SEO 最佳实践——涵盖视频、播放列表、评论、频道、字幕、订阅等。

```shell
❯ npx skills add eat-pray-ai/yutu --skill youtube-automation
```

完整的支持操作列表请参见 [skills/youtube-automation/SKILL.md](skills/youtube-automation/SKILL.md)。

## 使用方法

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

## 功能特性

请参考 [FEATURES.md](docs/FEATURES.md) 获取更多信息。

## 赞助

如果 `yutu` 帮你节省了时间，欢迎在 GitHub 上点个 [⭐ Star](https://github.com/eat-pray-ai/yutu)，让更多人发现这个项目。

你也可以通过捐赠（支付宝 / 微信）支持项目开发，详见 [yutu.ifor.dev](https://yutu.ifor.dev/#donate)。感谢你的支持！💖

## 贡献

请参考 [CONTRIBUTING.md](docs/CONTRIBUTING.md) 获取更多信息。
