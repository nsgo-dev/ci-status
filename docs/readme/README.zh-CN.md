<h1 align="center">ci-status</h1>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://ci.nsgo.dev"><img alt="在线演示" src="https://img.shields.io/badge/%E5%9C%A8%E7%BA%BF%E6%BC%94%E7%A4%BA-ci.nsgo.dev-2ea043"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://nsgo.dev"><img alt="官网" src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-nsgo.dev-0969da"></a>
  <a href="https://nsgo.dev/sponsors/"><img alt="赞助" src="https://img.shields.io/badge/%E8%B5%9E%E5%8A%A9-nsgo.dev-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  面向公开 GitHub 组织的 CI 观测站。它把 GitHub Actions 运行记录拉进 PostgreSQL，并用 NSGo 画成一场实时的建造游戏。
</p>

<p align="center">
  <img src="../../docs/showcase.gif" alt="用实时 GitHub Actions 数据驱动的建造游戏">
</p>

## 功能

- 每个仓库一栋楼，随等级长高；运行中的任务有工人施工，失败的会着火。
- 默认分支一直红着时出现 BUG Boss，修好后换成和平横幅。
- 最近运行、仓库连胜与健康条、每日任务，以及近七天的热力格。
- 组织内 CI 工作流的成功率、耗时、并发和发现。
- 在 GitHub 速率限制内轮询，每个仓库都有页数、时间和任务采样预算。
- 只存储和展示公开仓库，GitHub 令牌不会离开服务器的环境变量。

## 本地运行

需要 Go 1.27.5 或更新版本和 Docker。不需要 Node；首次构建会下载固定版本的 NSGo 模块。

在存储库根目录执行：

```sh
cp .env.example .env
# Set POSTGRES_PASSWORD in .env and the password value in DATABASE_URL.
docker compose up -d
make migrate
GITHUB_TOKEN=$(gh auth token) make sync-demo
make dev
```

打开 http://localhost:8099。`make dev` 会构建 NSGo 网页应用并由 Go 服务器提供，之后服务器会自行持续同步。

## 同步单个仓库

```sh
GITHUB_TOKEN=$(gh auth token) make sync-project PROJECT=owner/repo
```

同步命令会拒绝私有仓库，不为它们存储任何数据。其他选项（如 `-org`、`-all` 和 `-json`）见 `go run ./cmd/sync -h`。

## 配置

服务器和同步命令读取环境变量，Makefile 还会加载 `.env`。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `DATABASE_URL` | — | PostgreSQL 连接串 |
| `GITHUB_TOKEN` | 空 | 同步必需；匿名访问的额度太小 |
| `ADDR` | `:8099` | HTTP 监听地址 |
| `SYNC_INTERVAL` | `5m` | 调度间隔 |
| `SYNC_PROJECT_LIMIT` | `6` | 每次调度同步的项目数 |
| `SYNC_MAX_PAGES` | `3` | 每个项目每次同步的页数预算 |
| `SYNC_TIMEOUT` | `60s` | 每个项目每次同步的时间预算 |
| `JOBS_PER_PROJECT` | `6` | 每个工作流每次同步的任务采样预算 |
| `DEMO_ORG` | `nsgo-dev` | 同步和展示的组织 |
| `WEB_DIR` | `web/dist/site` | 构建好的网页应用目录 |

页面的描述、分享图和规范网址在 `web/nsgo.yaml` 的 `web` 下设置。

## 部署

`docker build .` 生成一个镜像，在同一个源上提供 API 和网页应用。服务器启动时执行迁移，镜像里还带有同步命令 `ci-status-sync`。它以 UID 10001 运行，可使用只读根文件系统。

每次推送到 `master` 且测试通过后会发布 `ghcr.io/nsgo-dev/ci-status:0.1.<run number>`。https://ci.nsgo.dev 上的公开实例会自动拉取最新标签。

## 开发

在存储库根目录执行：

```sh
make build
make test
make web-build
make web-test
```

`make test` 和 `make web-test` 不需要数据库、网络或令牌。改代码前先读 [ARCHITECTURE.md](../../ARCHITECTURE.md)，开拉取请求前先读 [CONTRIBUTING.md](../../CONTRIBUTING.md)。漏洞请按 [SECURITY.md](../../SECURITY.md) 私下报告，不要开公开 Issue。

## 许可证

Copyright 2026 nsgo-dev。采用 [Apache License 2.0](../../LICENSE) 许可，贡献也按同样条款接受。网页构建包含 NSGo；其列出的第三方作品见 [NOTICE](../../NOTICE) 和 NSGo 自己的 NOTICE。
