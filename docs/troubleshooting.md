# 常见错误与排查手册

第一次开发 UniClipboard 插件时最容易踩的坑都在这里，按现象直接对照排查。

---

## 1. Go 构建与依赖问题

| 现象 | 原因 | 解决方法 |
|---|---|---|
| `go get github.com/uniclipboard/unic` 报 404 / unknown import path | 主仓库的 Go module 名是 `github.com/uniclipboard/unic`，但 GitHub 仓库名是 `github.com/UniClipboard/UniClipboard` | 在 `go.mod` 中保留 `replace github.com/uniclipboard/unic => github.com/UniClipboard/UniClipboard v0.0.0-...`（模板已预配置） |
| `unic plugin install --build` 报本地路径不存在 | `go.mod` 里误提交了本地相对路径 `replace`（如 `=> ../UniClipboard`） | 改回指向 GitHub 固定版本的 `replace`，不要提交本地路径 |
| `unic plugin install --build` 报 `missing go.sum entry` | 安装器强制执行 `go build -mod=readonly` | 本地执行 `go mod tidy` 并提交 `go.sum` |

---

## 2. 安装与清单 (`spec.toml`) 问题

| 现象 | 原因 | 解决方法 |
|---|---|---|
| 安装提示需要 `--build` | `spec.toml` 没有匹配当前 `GOOS`/`GOARCH` 的 `[[artifacts]]`，或对应 Release 资产不存在 | 本地调试时加 `--build`；正式发布前运行 `scripts/package.sh` 上传 6 平台资产并更新 `spec.toml` |
| 安装报 SHA-256 摘要不匹配 | 改完代码重新编译了资产但忘了更新 `spec.toml`，或 Release 资产与提交时的不一致 | 用同一批构建产物计算哈希写入 `spec.toml` 后再上传 Release（摘要错误不会自动回退 `--build`） |
| 同一 ID 无法安装 | 已从另一个 GitHub 仓库安装了相同 `id` 的插件 | 安装器禁止静默覆盖不同仓库的同 ID 插件；先 `unic plugin uninstall <id>` |
| 清单被拒绝（invalid manifest） | `id` 不符合 `[a-z][a-z0-9]*(\.[a-z][a-z0-9_-]*)+`、`name` > 64 字符、`summary` > 200 字符、或 `[i18n.<lang>]` 含未知键 | 对照 `docs/contracts/plugin-contract.md` 检查字段格式与长度 |

---

## 3. 启动、握手与配置问题

| 现象 | 原因 | 解决方法 |
|---|---|---|
| 启动时握手失败 | `spec.toml` 与代码里 `Spec()`（或 Lua 返回表）的 `id`、`version`、`api_version`、`capabilities`、`actions`、`settings_sha256` 不一致 | 运行 `sh scripts/verify.sh`，模板里的 `plugin_test.go` 会自动检查 `Spec()` 与 `spec.toml`、`settings.schema.json` 一致性 |
| 启动报 `invalid_config` | `Init` 遇到了未声明的配置键、类型错误、或 `spec.toml` 的 `[config]` 默认值不满足 Schema 约束 | 检查 `config.go` 的 `default` / `enum` / `minimum` / `maximum`，重新 `go generate ./...` 并同步更新 `settings_sha256` |
| 插件已启用但未运行 | 启用或修改 Go 插件配置后未重启 `unicd`；或存在未填写的必填设置项（`required: true` 且无默认值） | 重启 `unicd`，并通过 `unic plugin list` 和 `unic plugin settings show <id>` 检查状态 |
| 能力声明被拒绝 | `capabilities` 声明了 `action` 但未声明 `actions` 列表（或反之）；或声明了能力但未实现对应接口 | 确保 `Spec().Capabilities`、`Spec().Actions` 和实现的 Go 接口 / Lua 回调一一对应 |

---

## 4. 运行期问题

| 现象 | 原因 | 解决方法 |
|---|---|---|
| Processor 总是超时 | `Process` 默认超时仅 **200ms**，回调里做了网络请求或耗时扫描，且未检查 `ctx.Err()` | 绝不在 `Process` 中联网；限制扫描文本前缀大小（如 64 KiB）；耗时/联网工作请改用 `Action` 或 `Enricher` |
| Action 执行失败 | `Run` / `run_action` 没有调用 `SetText`，或调用了超过一次，或超过 `timeout_ms`（默认 10s） | 确保每条分支恰好调用一次 `SetText`；长耗时 Action 在 `spec.toml` 和 `ActionSpec` 中设置 `timeout_ms`（最大 300000） |
| 插件反复变为 `unavailable` | Go 插件 60 秒内崩溃超过 3 次；或 Lua 插件触发了超时/指令数/内存预算限制 | 用 `e2e/process` 测试复现并修复 panic/死循环；Go 需重启插件或 `unicd`，Lua 修复并保存脚本即可重载 |
| 写了 `fmt.Println` 或 `log.Println` 看不到输出 | Go 插件使用 stdout 进行二进制帧 RPC，`stderr` 会被宿主丢弃 | **绝不要向 `stdout` 打印任何内容**（会破坏 RPC 帧！）；调试请用 `go test -race ./...` 和 `e2e/process` |
| Lua 报 `attempt to index a nil value`（`os`/`io`/`print`/`require`） | Lua 运行在受限沙箱 VM 中，这些全局库已被禁用 | 移除对 `os`/`io`/`require`/`print` 的依赖；给用户的简短提示改用 `ctx:notify("...")` |
| Lua `ctx:set_expire("10m")` 报错 | `set_expire` 只接受正整数毫秒 | 改用整数毫秒，例如 10 分钟写 `ctx:set_expire(600000)` |
