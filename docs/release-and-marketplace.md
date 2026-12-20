# 打包、发布与上架官方插件市场

当你的插件功能开发完成并通过验证后，按下面清单发布，让所有 UniClipboard 用户无需安装 Go 工具链即可一键安装。

---

## 1. 发布前自检清单

- [ ] 仓库为公开 GitHub 仓库，命名符合 `unic-plugin-<slug>`（例如 `unic-plugin-jsonfmt`）。
- [ ] `spec.toml` 中的 `id`、`version`、`api_version`、`capabilities`、`actions` 与代码完全一致。
- [ ] （Go）`settings.schema.json` 已重新生成（`go generate ./...`），且 `spec.toml` 中的 `settings_sha256` 与之匹配。
- [ ] （Go）`go.mod` 中没有任何本机绝对路径或相对路径的 `replace`（保留指向 `github.com/UniClipboard/UniClipboard` 的固定版本）。
- [ ] （Go）`sh scripts/verify.sh` 全绿通过。
- [ ] 隐私检查：代码、日志、报错、通知中绝不包含剪贴板正文或凭据。

---

## 2. 发布 Lua 插件

### 方式 A：GitHub Actions 一键发版（推荐）

初始化为 Lua 插件后，仓库自带 `.github/workflows/ci.yml` 和 `.github/workflows/release.yml`：

1. 在 GitHub 仓库页面打开 **Actions → Release → Run workflow**，输入版本号（不含 `v`，如 `0.1.0`）。
2. Workflow 会自动：
   - 同步更新 `spec.toml` 与 `main.lua` 中的 `version`
   - 提交 `release: v0.1.0` 并打 `v0.1.0` tag
   - 创建 GitHub Release
   - 在运行摘要（Job Summary）里直接生成一段**已填好 40 位 commit SHA** 的 `registry.json` 片段，复制即可去市场提 PR！

### 方式 B：本地手动打 tag

```sh
# 更新 spec.toml 与 main.lua 中的 version 后提交
git tag v0.1.0
git push origin main v0.1.0
```

在干净的 `UNIC_HOME` 中验证安装：

```sh
export UNIC_HOME=/tmp/unic-release-check
unic plugin install https://github.com/<owner>/unic-plugin-<slug> --ref v0.1.0 --enable
unic plugin list
```

---

## 3. 发布 Go 插件（含 6 平台预编译包）

UniClipboard 安装器会读取**所选 commit 里的 `spec.toml`**，再根据 `[[artifacts]]` 中的 `release`、`asset`、`sha256` 去下载同仓库 GitHub Release 资产。因此 `spec.toml` 中的 `sha256` 必须与上传到 Release 的 `.tar.gz` **逐字节完全一致**。

### 方式 A：GitHub Actions 一键发版闭环（推荐）

初始化为 Go 插件后，仓库自带 `.github/workflows/release.yml`：

1. 在 GitHub 仓库页面打开 **Actions → Release → Run workflow**，输入版本号（不含 `v`，例如 `0.1.0`）。
2. Workflow 会自动完成完整闭环（无需本地交叉编译，也彻底避免本机与 CI Go 版本差异导致的 SHA-256 不一致）：
   - 更新 `spec.toml` 与 `plugin.go` 的版本号，并运行 `sh scripts/verify.sh`
   - 构建 6 个平台（`darwin`/`linux`/`windows` × `amd64`/`arm64`）的确定性 `.tar.gz`
   - 把精确的 `[[artifacts]]` + `sha256` **自动回写**到 `spec.toml`，再次运行 `verify.sh` 复核
   - 提交 `release: v0.1.0` 并推送 `v0.1.0` tag
   - 创建 GitHub Release 并上传刚才那 6 个 `.tar.gz`
   - 在 Job Summary 中输出可直接粘贴到 `UniClipboard/unic-plugins/registry.json` 的 JSON 片段（已填入锁定 commit SHA）

> 如果你的默认分支开启了分支保护不允许 `github-actions[bot]` 直接 push，请使用下面的方式 B，或为分支规则放行 Release workflow。

### 方式 B：本地构建 + `gh release create`

```sh
# 1. 更新 spec.toml 与 plugin.go 中的版本号为 0.1.0，先跑一次 verify
sh scripts/verify.sh

# 2. 构建 6 个平台的确定性 .tar.gz，并打印可直接粘贴进 spec.toml 的 [[artifacts]] 片段
sh scripts/package.sh .cache/package

# 3. 把输出的 [[artifacts]] 片段更新到 spec.toml，然后提交并打 tag
git add spec.toml plugin.go
git commit -m "release: v0.1.0"
git tag v0.1.0
git push origin main v0.1.0

# 4. 创建 GitHub Release 并上传刚才生成的 6 个 .tar.gz（不要重新构建！）
gh release create v0.1.0 .cache/package/*.tar.gz \
  --title "v0.1.0" \
  --notes "Initial release"
```

### 验证无 `--build` 预编译安装

```sh
export UNIC_HOME=/tmp/unic-release-check
unic plugin install https://github.com/<owner>/unic-plugin-<slug> --ref v0.1.0 --enable
unic plugin list
```

确认输出中的来源为 `prebuilt`，且没有触发源码构建。

---

## 4. 上架 UniClipboard 官方插件市场

1. Fork [UniClipboard/unic-plugins](https://github.com/UniClipboard/unic-plugins)。
2. 从 Release workflow 的 **Job Summary** 中复制自动生成的 JSON 片段（或按下面模板填写），追加到 `registry.json` 的 `plugins` 数组中（`ref` 填发布 commit 的完整 40 位 SHA）：

```json
{
  "id": "yourname.slug",
  "icon": "tag",
  "name": "你的插件名称",
  "author": "你的名字或组织",
  "official": false,
  "category": "text",
  "version": "0.1.0",
  "summary": "一句话介绍插件做什么（建议 ≤ 60 字）。",
  "description": "详细介绍适用场景、核心功能和注意事项。",
  "highlights": [
    "亮点 1",
    "亮点 2"
  ],
  "how_to": [
    "在插件市场安装并启用插件，重启服务",
    "在剪贴板历史中体验自动打标或右键动作"
  ],
  "privacy": "说明是否联网、会上传什么数据、不记录剪贴板原文。",
  "zero_config": true,
  "repository": "https://github.com/<owner>/unic-plugin-<slug>",
  "ref": "<40位完整commit SHA>",
  "build_fallback": true,
  "capabilities": ["processor", "action"]
}
```

- `category` 仅允许：`share`、`text`、`organize`、`sync`。
- `icon` 可用内置图标名：`chat`、`code`、`devices`、`edit`、`file`、`filter`、`folder`、`globe`、`image`、`link`、`lock`、`package`、`send`、`shield`、`tag`、`text`（或通过 `icon_png` 提供 ≤ 64 KiB、1–256px 的 base64 PNG）。
- 提交 PR 到 `UniClipboard/unic-plugins`，合并后官方镜像 `https://plugins.uniclipboard.app` 与桌面端插件市场即可搜到你的插件。
