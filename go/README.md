# Go 插件开发指南（Starter Plugin）

本目录是一个开箱即用的 UniClipboard Go 外部进程插件模板，内置：
- **Processor**：自动为包含关键词（默认 `TODO`/`FIXME`）的文本打标签（默认 `starter:todo`），不修改正文。
- **Action**：提供 `trim`（去除首尾空白）与 `upper`（转为大写）两个文本动作。
- **Settings Schema**：由 `config.go` 自动生成 `settings.schema.json`，桌面端与 CLI 自动渲染中英文设置表单。
- **Process E2E**：无需启动 `unicd`，直接拉起真实插件子进程并挂载到真实 `engine.Engine` 进行端到端验证。

---

## 目录分层

```text
.
├── spec.toml                    # 插件清单（ID/版本/能力/i18n/Schema 摘要/预编译产物）
├── config.go                    # 配置 struct（Schema 唯一事实源）
├── settings.schema.json         # 自动生成的设置 Schema（勿手改）
├── plugin.go                    # SDK 适配层（Spec/Init/Start/Close/Process/Run）
├── plugin_test.go               # 单元测试 + Schema/Manifest 一致性守卫
├── cmd/
│   ├── unic-plugin-starter/     # 二进制入口：plugin.Serve(...)
│   └── schema/                  # Schema 生成工具
├── internal/logic/              # 纯业务逻辑层（与 RPC 解耦）
├── e2e/process/                 # 真实子进程 RPC 端到端测试
├── scripts/
│   ├── verify.sh                # 一键校验（vet + 单测 + 契约守卫 + 子进程 E2E）
│   └── package.sh               # 6 平台确定性交叉编译并输出 [[artifacts]] TOML
└── Makefile                     # 常用命令快捷入口
```

---

## 常用命令

```sh
# 1. 修改 config.go 后重新生成 settings.schema.json，并打印新的 settings_sha256
make schema

# 2. 运行全部测试（含真实子进程 RPC E2E 与 Schema/Manifest 一致性检查）
make verify

# 3. 单独构建本机可执行文件（输出到 dist/）
make build

# 4. 为 6 个平台交叉编译确定性 .tar.gz，并输出 [[artifacts]] 片段
make package
```

---

## 本地集成到 `unic`

```sh
# 推送到公开 GitHub 仓库后，在隔离 UNIC_HOME 中安装测试：
export UNIC_HOME=/tmp/unic-plugin-dev
unic plugin install https://github.com/<owner>/unic-plugin-<slug> --ref main --build --enable
unic plugin list
unicd
```

更多细节（隔离测试、发布 6 平台预编译包、上架插件市场、常见报错排查）见根目录的 [`docs/`](../docs/) 文档。
