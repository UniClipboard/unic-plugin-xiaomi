# UniClipboard 插件架构与心智模型

如果你是第一次给 UniClipboard（`unic`）写插件，花 5 分钟读完这一页，就能避开 90% 的设计误区。

---

## 1. 宿主（Engine）与插件的边界

UniClipboard 的核心原则是**宿主负责安全与状态，插件负责业务扩展**：

- **宿主（Engine）拥有**：系统剪贴板读写、本机 SQLite 历史库、设备信任与加密同步、配额与资源限制、插件进程与沙箱生命周期。
- **插件拥有**：特定领域的内容识别/打标逻辑、用户触发的内容变换、第三方服务协议与凭据、自定义设置项。
- **隐私硬约束**：插件不得在日志、报错或通知里输出剪贴板正文、文件名或密钥。外部 Go 插件的 `stderr` 会被宿主丢弃，自由文本错误也不会跨进程传回宿主。

---

## 2. 剪贴板处理流水线

每次用户复制（`captured`）或收到其他设备同步内容（`received`）时，条目会按顺序经过：

```text
Capture / Receive
      │
      ▼
Processing 阶段（串行执行已启用的 Processor）
  ├── 1. guard 子阶段（processor_stage = "guard"，如敏感内容拦截）
  └── 2. annotate 子阶段（默认，如自动打标签、设置过期时间）
      │
      ▼
Commit（persist=true 写入本机历史；persist=false 仅内存临时态）
      │
      ├──▶ Sync（sync=true 时派发给已启用的同步后端）
      ├──▶ Observer（只读事件通知：clipboard.committed 等，仅含 ItemID）
      └──▶ Enricher（Go 专属，异步后台富化：生成搜索文本/标签/预览卡片）
```

而 **Action** 不在自动流水线里，只有在用户在历史列表右键菜单、工具栏或快捷面板中**主动点击**时才执行，并把结果作为一条新的历史记录（`origin = action`）提交，**绝不覆盖原条目**。

---

## 3. 五种插件能力怎么选？

| 能力 (`capabilities`) | Go | Lua | 触发时机 | 能做什么 | 不能做什么 |
|---|---|---|---|---|---|
| `processor` | 支持 | 支持 | `captured` / `received` 自动触发 | `AddTag`、`RemoveTag`、`SetPersist`、`SetSync`、`SetExpire` | **不能改正文**；默认 200ms 超时，禁止网络请求 |
| `action` | 支持 | 支持（仅文本） | 用户手动触发 | 读取选中内容（Go 支持 text/image/files），调用一次 `SetText` 返回新文本 | 不可修改原条目或标签；不能调用 0 次或多次 `SetText` |
| `observer` | 支持 | 支持 | `committed` / `updated` / `deleted` / `expired` / `pasted` / `app.*` | 只读监听事件（如计数、桌面通知） | 事件不含正文，无法回滚或修改条目 |
| `enricher` | 支持 | 暂不支持 | Commit 后异步（`on_commit` / `on_demand` / `manual`） | 生成派生搜索文本、附加标签、版本化预览卡片（如 `link_preview.v1`） | 不阻塞 Commit/Sync，不改原正文/同步策略 |
| `sync_backend` | 支持 | 禁止 | 同步派发与接收 | 对接第三方同步协议或外部渠道 | 需实现专用 `SyncBackend` 契约 |

---

## 4. 插件生命周期

### Go 外部进程插件

```text
spawn 子进程 ──▶ stdin/stdout 二进制帧握手（校验 ID/Version/APIVersion/Capabilities/Actions/SettingsSHA256）
      │
      ▼
   Init(ctx, host, cfg)   ← 严格校验配置，绝不联网
      │
      ▼
   Start(ctx)             ← 可启动后台 goroutine
      │
      ▼
   回调阶段（Process / Run / OnEvent / Enrich，同实例串行执行）
      │
      ▼
   Close(ctx)             ← 幂等释放资源，默认 5 秒退出窗口
```

- 崩溃退避：进程异常退出后，Engine 按 `1s → 2s → 4s` 自动重启；60 秒内超过 3 次会标记为 `unavailable`，需手动重启恢复。
- 父进程管道 EOF 时，`plugin.Serve` 会自动取消后台任务并退出，避免孤儿进程。

### Lua 沙箱脚本插件

```text
load 脚本 ──▶ 校验返回表的 id/version/api_version/capabilities 与 spec.toml 一致
      │
      ▼
   init(host, config) ──▶ start() ──▶ process(ctx) / run_action(ctx) / on_event(ev) ──▶ close()
```

- 无独立子进程，运行在带指令数与内存预算的受限 Lua VM 中。
- 本地目录 `$UNIC_HOME/plugins/lua/<name>/` 支持**保存即热替换**（前提是 ID、版本、API 版本、能力未变）。

---

## 5. 标准目录分层建议（Go 插件）

```text
.
├── spec.toml                 # 声明层：清单、能力、多语言展示、Schema 哈希、预编译产物
├── config.go                 # 配置层：带 struct tag 的 Config（Schema 的唯一事实源）
├── settings.schema.json      # 产物层：由 go generate 生成，给桌面端与 CLI 渲染设置表单
├── plugin.go                 # 适配层：实现 plugin.Plugin / Processor / Actor，桥接 SDK 与业务
├── plugin_test.go            # 契约守卫：单测 + Schema 漂移检查 + spec.toml 哈希校验
├── cmd/
│   ├── unic-plugin-<slug>/   # 进程入口：只做 plugin.Serve(New())，零业务逻辑
│   └── schema/               # 开发期工具：生成 settings.schema.json 并输出 SHA-256
├── internal/<domain>/        # 核心业务层：纯 Go 逻辑，不依赖 RPC/Engine，单测极快
├── e2e/process/              # 进程集成层：真实子进程 RPC + 真实 engine.Engine 端到端测试
└── scripts/                  # 工程脚本：verify.sh（验收）与 package.sh（6 平台打包）
```

> **为什么把业务逻辑放进 `internal/`？**
> 这样你的核心规则/算法/客户端完全不依赖 `plugin` RPC 胶水代码，既方便写毫秒级单测，也方便 AI Agent 精准定位和重构。

---

## 6. 扩展更多能力（Observer / Enricher）

模板默认实现了 `processor` + `action`。如果你还想扩展：

- **添加 `observer`**：
  1. 在 `spec.toml` 与 `Spec().Capabilities` 中加入 `"observer"`。
  2. 在 `spec.toml` 的 `events` 中加入需要订阅的事件（如 `"clipboard.committed"`）。
  3. Go 实现 `OnEvent(ctx context.Context, ev plugin.Event) error`；Lua 在返回表中增加 `on_event = function(ev) ... end`。
- **添加 `enricher`（仅 Go）**：
  1. 在 `spec.toml` 与 `Spec().Capabilities` 中加入 `"enricher"`，并声明 `[enricher]`（`accepts`、`required_tags`、`triggers`、`annotations`、`timeout_ms`）。
  2. 实现 `plugin.Enricher` 接口的 `Enrich(ctx context.Context, c plugin.EnrichContext) error`。
  3. 详细契约见主仓库 `docs/contracts/plugin-contract.md#asynchronous-history-enricher`。
