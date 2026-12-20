# 本地快速测试与集成到 unic

开发插件最怕“改一行代码要重启半天，还把自己的日常剪贴板搞乱”。推荐采用**三层递进验证**，从毫秒级单测到真实 `unicd` 隔离节点。

---

## 第 1 层：无需启动 `unicd` 的毫秒级测试（最常用）

### Go 插件

```sh
# 一键运行：go vet + Schema 漂移检查 + 单元测试 + 真实子进程 RPC E2E
sh scripts/verify.sh
```

`e2e/process/plugin_test.go` 使用 `TestMain` 自启动技巧：测试二进制自己以子进程方式运行 `plugin.Serve(...)`，并挂载到真实的 `engine.Engine` 中。也就是说：
- **不需要**本机安装或启动 `unicd`；
- **不需要**推送到 GitHub；
- 就能完整验证真实 stdin/stdout RPC 握手、配置校验、Processor 打标、Action 变换与通知回调！

### Lua 插件

模板仓库内建了基于真实 UniClipboard `engine.Engine` Lua 沙箱的测试（在模板仓库根目录执行）：

```sh
(cd go && go test -race ./e2e/lua/... -v)
```

---

## 第 2 层：隔离 `UNIC_HOME` 节点集成（不污染日常数据）

任何时候做真实 `unic` / `unicd` 联调，**务必先设置一个临时 `UNIC_HOME`**：

```sh
export UNIC_HOME=/tmp/unic-plugin-dev
```

这样所有的配置、SQLite 历史库和插件目录都会写在 `/tmp/unic-plugin-dev`，完全不影响你平时使用的 UniClipboard。

---

## 第 3 层：按语言快速集成到本机 `unic`

### 方案 A：Lua 插件（本地目录 + 保存即热重载）

Lua 插件开发体验最快——直接放到 `$UNIC_HOME/plugins/lua/<名称>/` 即可被 `unicd` 自动发现：

```sh
# 1. 使用隔离节点（可选，去掉则集成到默认节点）
export UNIC_HOME=/tmp/unic-plugin-dev

# 2. 使用模板自带脚本链接/复制到 $UNIC_HOME/plugins/lua/
sh scripts/link-local.sh

# 3. 查看插件列表（此时应显示已发现但未启用）
unic plugin list

# 4. 启用插件
unic plugin enable <your-plugin-id>

# 5. 启动或重启 unicd（可在另一个终端运行）
unicd
```

- **热重载**：运行起来后，只要不改 `id` / `version` / `api_version` / `capabilities`，直接修改 `main.lua` 并保存，宿主会自动原子热替换，无需重启 `unicd`！
- **查看/修改设置**：
  ```sh
  unic plugin settings show <your-plugin-id>
  echo '{"values":{"tag":"my-todo","keywords":["TODO","URGENT"]}}' | unic plugin settings save <your-plugin-id> -
  ```

### 方案 B：Go 外部进程插件（通过 GitHub 仓库 `--build` 安装）

UniClipboard 安装器从 GitHub 仓库锁定 commit 拉取并校验 Go 插件（不从任意本地路径直接加载未锁定二进制）：

```sh
# 1. 确保已推送到你的 GitHub 仓库（公开仓库）
git push origin main

# 2. 在隔离节点中用 --build 从源码安装并启用
export UNIC_HOME=/tmp/unic-plugin-dev
unic plugin install https://github.com/<owner>/unic-plugin-<slug> --ref main --build --enable

# 3. 检查安装与运行状态
unic plugin list

# 4. 启动或重启 unicd
unicd
```

> **提示**：
> - 没有发布预编译 Release 资产前，安装时必须加 `--build`，且本机需要安装与 `go.mod` 兼容的 Go 工具链。
> - 安装器只执行 `go build -mod=readonly`，**不会**执行 `go generate` 或仓库里的 shell 脚本，所以 `settings.schema.json` 和 `go.sum` 必须随 commit 提交。
> - 修改代码并 push 新 commit 后，用 `--replace` 覆盖安装并重启 `unicd`：
>   ```sh
>   unic plugin install https://github.com/<owner>/unic-plugin-<slug> --ref main --build --replace
>   ```
> - 想回退到上一个版本：`unic plugin rollback <your-plugin-id>`，然后重启 `unicd`。

---

## 第 4 层：验证剪贴板效果

启动 `unicd` 后，可以用 `unic` CLI 快速端到端验证（无需打开桌面端）：

```sh
# 1. 写入一条包含关键词的文本，验证 Processor 自动打标
printf 'TODO: finish plugin docs' | unic copy
unic history list

# 2. 查看并运行插件提供的 Action
unic action list
unic action run <history-id> <your-plugin-id>/upper

# 3. 调整插件设置
unic plugin settings show <your-plugin-id>
echo '{"values":{"tag":"urgent","notify":true}}' | unic plugin settings save <your-plugin-id> -
```

> Go 插件修改设置后需重启 `unicd` 生效；Lua 插件修改设置后会自动热替换生效。
