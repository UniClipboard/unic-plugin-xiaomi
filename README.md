# UniClipboard 插件模板仓库 (`unic-plugin-template`)

这是一个面向**第一次开发 UniClipboard (`unic`) 插件的新人**与 **AI Coding Agent** 的官方双语（**Go + Lua**）插件模板仓库。

点击 GitHub 右上角的 **Use this template** 创建你自己的插件仓库（推荐命名为 `unic-plugin-<slug>`），运行一行初始化脚本，即可获得完整的目录分层、设置表单 Schema、自动化测试、本地集成指引与跨平台发布流水线。

---

## 1. 先选语言：Go 还是 Lua？

| 维度 | Go 外部进程插件 (`go/`) | Lua 沙箱脚本插件 (`lua/`) |
|---|---|---|
| **适合场景** | 复杂逻辑、网络请求、文件/图片处理、第三方 API、生产级插件 | 轻量文本打标、简单文本变换、快速原型 |
| **支持的能力** | `processor`、`action`（文本/图片/文件）、`observer`、`enricher`、`sync_backend` | `processor`、`action`（仅文本）、`observer` |
| **运行方式** | 独立可执行程序 + stdin/stdout 二进制帧 RPC | 内置受限 Lua 沙箱 VM（无网络/文件 I/O） |
| **设置界面** | 从 Go `struct` 自动生成 `settings.schema.json` | 手写 `settings.schema.json` |
| **本地调试** | 真实子进程 E2E（无需启动 `unicd`）+ 隔离 `UNIC_HOME` | 放入 `$UNIC_HOME/plugins/lua/`，保存即热重载 |
| **分发方式** | 6 平台预编译 `.tar.gz` + `--build` 源码兜底 | 纯源码仓库，无需编译 |

> **不确定选哪个？** 如果只是给文本自动打标签或做纯文本变换，选 **Lua** 5 分钟就能跑起来；如果需要联网、读图片/文件、调用外部库、或者计划长期维护上架市场，选 **Go**。

---

## 2. 5 分钟快速开始

### 方式 A：使用初始化脚本（推荐）

1. 在 GitHub 点击 **Use this template** 创建新仓库（命名约定：`unic-plugin-<slug>`，例如 `unic-plugin-jsonfmt`）。
2. 克隆到本地后，运行一键初始化脚本，把选中的语言模板提升到仓库根目录并自动替换占位符：

```sh
# 初始化一个 Go 插件
./scripts/init.sh \
  --lang go \
  --id yourname.jsonfmt \
  --slug jsonfmt \
  --name "JSON Formatter" \
  --module github.com/yourname/unic-plugin-jsonfmt

# 或者初始化一个 Lua 插件
./scripts/init.sh \
  --lang lua \
  --id yourname.jsonfmt \
  --slug jsonfmt \
  --name "JSON Formatter"
```

3. 验证模板能直接跑通：

```sh
# Go 插件：运行单元测试 + Schema 一致性检查 + 真实子进程 RPC 端到端测试
sh scripts/verify.sh

# Lua 插件：链接到本地 unic 测试目录
sh scripts/link-local.sh
```

### 方式 B：直接让 AI Agent 帮你初始化

本仓库内置了 [`AGENTS.md`](./AGENTS.md)（以及兼容 Claude Code 的 [`CLAUDE.md`](./CLAUDE.md)）。直接对你的 AI Agent 说：

> “请阅读 `AGENTS.md`，帮我用 `./scripts/init.sh` 初始化一个 Go（或 Lua）插件，ID 叫 `yourname.foo`，功能是……”

### 方式 C：不克隆，直接试用本模板仓库的示例插件

本仓库的 `go/` 和 `lua/` 目录本身就是合法的插件包，可以直接在隔离的 `UNIC_HOME` 里体验安装：

```sh
export UNIC_HOME=/tmp/unic-template-demo

# 试用 Go 示例（源码构建安装）
unic plugin install https://github.com/UniClipboard/unic-plugin-template --path go --build --enable

# 试用 Lua 示例
unic plugin install https://github.com/UniClipboard/unic-plugin-template --path lua --enable
```

---

## 3. 仓库结构与分层说明

```text
unic-plugin-template/
├── README.md                    # 本文档：新人入口与速查
├── AGENTS.md                    # AI Agent 开发规范、契约红线与校验清单
├── CLAUDE.md                    # 指向 AGENTS.md
├── scripts/
│   └── init.sh                  # 一键初始化脚本（提升 go/ 或 lua/ 到仓库根目录）
├── docs/
│   ├── architecture.md          # 插件心智模型：生命周期、能力边界与扩展指南
│   ├── local-integration.md     # 本地快速集成与隔离调试指南（Go & Lua）
│   ├── release-and-marketplace.md # 跨平台打包、GitHub Release 与上架市场指南
│   └── troubleshooting.md       # 新人高频踩坑与错误码速查表
├── go/                          # 完整 Go 插件模板（Processor + Action + Settings Schema）
│   ├── spec.toml                # 插件清单（ID/能力/多语言/图标/Schema/预编译产物）
│   ├── config.go                # Go 配置 struct（通过 go generate 生成 Schema）
│   ├── settings.schema.json     # 便携设置 Schema（桌面与 CLI 自动渲染表单）
│   ├── plugin.go                # SDK 适配层（Spec/Init/Start/Close/Process/Run）
│   ├── plugin_test.go           # 单元测试 + Schema/Manifest 一致性守卫
│   ├── cmd/
│   │   ├── unic-plugin-starter/ # 二进制入口（仅调用 plugin.Serve）
│   │   └── schema/              # Schema 生成工具
│   ├── internal/
│   │   └── logic/               # 纯业务逻辑层（与 RPC 解耦，易测试）
│   ├── e2e/
│   │   └── process/             # 真实子进程 RPC 端到端测试（接入真实 engine.Engine）
│   ├── scripts/
│   │   ├── verify.sh            # 一键验收脚本
│   │   └── package.sh           # 6 平台确定性打包并输出 [[artifacts]] TOML
│   └── Makefile                 # 常用命令快捷入口
└── lua/                         # 完整 Lua 插件模板（Processor + Action + Settings Schema）
    ├── spec.toml                # Lua 插件清单
    ├── settings.schema.json     # 便携设置 Schema
    ├── main.lua                 # 沙箱安全实现（Init 校验 + 自动打标 + 文本 Action）
    └── scripts/
        └── link-local.sh        # 一键链接到 $UNIC_HOME/plugins/lua/ 进行热重载调试
```

---

## 4. 示例插件包含什么能力？

`go/` 和 `lua/` 两个模板均内置了**等价的最小可运行组合示例**，覆盖最常用的 3 块能力：

1. **Processor（自动标注）**：捕获或收到剪贴板文本时，若命中配置中的关键词列表（默认 `["TODO", "FIXME"]`），自动打上可配置的标签（默认 `starter:todo`），**绝不修改剪贴板正文**。
2. **Action（用户主动变换）**：在历史右键菜单与工具栏提供 2 个动作：
   - `trim`：去除首尾空白
   - `upper`：转为大写
   触发后生成一条新的历史记录（`origin = action`），不破坏原条目。
3. **Settings Schema（自动生成设置界面）**：声明 `enabled`、`tag`、`keywords`、`notify` 四个配置项，附带中英文 i18n，桌面端与 CLI 自动生成校验与设置界面。

---

## 5. 新人必读文档地图

- **刚接触 unic 插件？** 先读 [插件架构与心智模型](docs/architecture.md)（5 分钟搞懂 `Processor` vs `Action` vs `Observer` vs `Enricher`）。
- **想在自己电脑的 unic 里跑起来？** 看 [本地快速集成与调试指南](docs/local-integration.md)。
- **写完了想发给别人或上架官方市场？** 看 [打包、发布与上架市场清单](docs/release-and-marketplace.md)。
- **遇到握手失败、超时、配置报错？** 查 [常见错误与排查手册](docs/troubleshooting.md)。
- **深入模板细节**：分别查看 [Go 模板说明](go/README.md) 与 [Lua 模板说明](lua/README.md)。

---

## 6. 官方契约与参考插件

- 主仓库文档与契约：[UniClipboard/UniClipboard](https://github.com/UniClipboard/UniClipboard)（`docs/contracts/plugin-contract.md`、`docs/contracts/clipboard-action-contract.md`、`docs/contracts/plugin-settings-contract.md`）
- 官方插件市场仓库：[UniClipboard/unic-plugins](https://github.com/UniClipboard/unic-plugins)
- 生产级参考插件：
  - Processor + Schema：[UniClipboard/unic-plugin-security](https://github.com/UniClipboard/unic-plugin-security)
  - Action（支持文本/图片/文件上传）：[UniClipboard/unic-plugin-wenshushu](https://github.com/UniClipboard/unic-plugin-wenshushu)
  - Sync Backend（外部渠道）：[UniClipboard/unic-plugin-syncclipboard](https://github.com/UniClipboard/unic-plugin-syncclipboard)
