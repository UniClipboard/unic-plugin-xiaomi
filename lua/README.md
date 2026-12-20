# Lua 插件开发指南（Starter Plugin）

本目录是一个开箱即用的 UniClipboard Lua 沙箱插件模板，无需编译即可运行，支持本地保存即热重载。

---

## 目录结构

```text
.
├── spec.toml                # 插件清单（ID/版本/能力/动作/i18n/Schema）
├── settings.schema.json     # 便携设置 Schema（桌面与 CLI 自动渲染设置界面）
├── main.lua                 # 沙箱安全插件实现（init / process / run_action / close）
└── scripts/
    └── link-local.sh        # 一键同步到 $UNIC_HOME/plugins/lua/<slug>/ 进行本地调试
```

---

## 本地快速调试（推荐隔离 `UNIC_HOME`）

```sh
# 1. 使用临时隔离节点，避免影响日常剪贴板数据
export UNIC_HOME=/tmp/unic-plugin-dev

# 2. 同步插件到 $UNIC_HOME/plugins/lua/
sh scripts/link-local.sh

# 3. 确认被发现并启用
unic plugin list
unic plugin enable example.starter-lua

# 4. 启动或重启 unicd
unicd
```

- **热重载**：运行起来后，只要不改 `id` / `version` / `api_version` / `capabilities`，修改 `main.lua` 并保存（或再次运行 `scripts/link-local.sh`）即可原子热替换生效。
- **沙箱限制提醒**：`os`、`io`、`require`、`print`、`debug` 与网络 API 在沙箱中均不可用；`ctx:set_expire(ms)` 只接受正整数毫秒（如 `600000` 表示 10 分钟）。

---

## 发布与安装

推送到公开 GitHub 仓库（推荐命名为 `unic-plugin-<slug>`）并打 tag 后，用户可直接安装：

```sh
unic plugin install https://github.com/<owner>/unic-plugin-<slug> --ref v0.1.0 --enable
```

更多细节见根目录的 [`docs/`](../docs/) 文档。
