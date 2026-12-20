# AGENTS.md — AI Agent Development Guide

This repository is the official dual-language (**Go + Lua**) starter template for UniClipboard (`unic`) plugins.

If you are an AI coding agent helping a developer create or modify a UniClipboard plugin from this template, follow these instructions strictly.

---

## 1. First-Time Bootstrap (Before Writing Feature Code)

If both `go/` and `lua/` directories still exist at the repository root, this repository has **not been initialized yet**.

Ask the user (or infer from their prompt) which language they want, their plugin ID (`<namespace>.<slug>`), slug, and display name, then run:

```sh
# For a Go plugin:
./scripts/init.sh \
  --lang go \
  --id <namespace>.<slug> \
  --slug <slug> \
  --name "<Display Name>" \
  --module github.com/<owner>/unic-plugin-<slug>

# For a Lua plugin:
./scripts/init.sh \
  --lang lua \
  --id <namespace>.<slug> \
  --slug <slug> \
  --name "<Display Name>"
```

`init.sh` promotes the chosen template to the repository root, replaces placeholders, installs the matching `AGENTS.md` and GitHub workflows, and removes the unused language folder.

---

## 2. Core UniClipboard Plugin Invariants (Do Not Violate)

1. **Identity & Naming**
   - Repository name convention: `unic-plugin-<slug>`.
   - Plugin ID regex: `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_-]*)+$` (max 128 bytes). Never use reserved IDs (`builtin.tailcat`, `builtin.preview`, `builtin.security`, `builtin.classify`).
   - Action ID regex: `^[a-z][a-z0-9_-]*$` (max 64 bytes, unique per plugin). External key is `<pluginID>/<actionID>`.
2. **Manifest ↔ Runtime Spec Parity**
   - `spec.toml` and runtime `Spec()` (Go) / returned table (Lua) MUST match exactly on `id`, `version`, `api_version`, `capabilities`, `processor_stage` (if set), `actions`, and `settings_sha256` (Go). Any mismatch causes handshake failure on startup.
3. **Capability Boundaries**
   - `processor`: runs on `clipboard.captured` / `clipboard.received`. Can ONLY mutate metadata (`AddTag`, `RemoveTag`, `SetPersist`, `SetSync`, `SetExpire`). **Cannot rewrite clipboard text.** Default timeout is **200ms** — never do network I/O inside `Process`.
   - `action`: runs ONLY on explicit user trigger. Must call `SetText` **exactly once** (Go `ActionContext.SetText` / Lua `ctx:set_text`). Go actions can accept `text`, `image`, `files`; Lua actions accept `text` only. `placements` and `post_actions` are required, non-empty, unique lists.
   - `observer`: read-only (`clipboard.committed`, `updated`, `deleted`, `expired`, `pasted`, `app.started`, `app.shutdown`). Events carry `ItemID` only, never clipboard content.
   - `enricher` (Go only): async post-commit indexing/preview (`CapEnricher`). Never blocks commit or sync.
4. **Strict Configuration & Schema**
   - `Init` MUST reject unknown config keys and invalid types (`plugin.ErrInvalidConfig` in Go, `error("invalid_config")` in Lua).
   - `Init` MUST NOT perform network access. Background work starts in `Start` and stops in `Close`.
   - When `config.go` changes in a Go plugin, ALWAYS regenerate `settings.schema.json` (`go generate ./...`) and update `settings_sha256` in `spec.toml`.
5. **Privacy & Logging (Hard Rule)**
   - **Never log, print, or include clipboard text, filenames, credentials, or tokens** in logs, errors, or `Host.Notify` messages.
   - In Go external plugins, `stderr` is discarded by the host and free-text error strings do not cross the RPC boundary (only stable error codes do).
6. **Go SDK `replace` Directive**
   - The upstream UniClipboard Go module path is `github.com/uniclipboard/unic`, hosted at `github.com/UniClipboard/UniClipboard`.
   - Keep the pinned `replace github.com/uniclipboard/unic => github.com/UniClipboard/UniClipboard v0.0.0-...` in `go.mod`.
   - **Never commit local filesystem `replace` paths** (e.g. `=> ../UniClipboard`) — `unic plugin install --build` runs `go build -mod=readonly` in an isolated staging directory.
7. **Lua Sandbox Rules**
   - No `os`, `io`, `package`, `require`, `dofile`, `loadfile`, `print`, `debug`, or network access.
   - `ctx:set_expire(ms)` takes a **positive integer in milliseconds** (e.g. `600000` for 10 min), not duration strings.
   - Keep `process` and `run_action` fast and bounded; hitting instruction/memory budgets marks the plugin unavailable until reloaded.

---

## 3. Repository Layout & Architecture Layers

When adding features to a **Go plugin**:
- `cmd/unic-plugin-<slug>/main.go`: Thin entrypoint only (`plugin.Serve(...)`). No business logic here.
- `config.go` + `cmd/schema/main.go` + `settings.schema.json`: Single source of truth for typed config & UI schema.
- `plugin.go`: SDK adapter layer (`Spec`, `Init`, `Start`, `Close`, `Process`, `Run`). Translates SDK types to/from `internal/`.
- `internal/<domain>/`: Pure, testable business logic with zero RPC/Engine coupling.
- `e2e/process/plugin_test.go`: Real subprocess RPC E2E harness using `engine.New` + `os.Executable()` self-exec. Always keep this green!

When adding features to a **Lua plugin**:
- `spec.toml`: Manifest, capabilities, actions, i18n, and optional `settings_schema`.
- `settings.schema.json`: Portable JSON Schema for Desktop/CLI settings UI.
- `main.lua`: Self-contained sandboxed Lua module returning the plugin table.

---

## 4. Verification Commands

Before finishing any change in this template repository:

```sh
# Verify Go template (vet, schema parity, unit tests, real subprocess RPC E2E)
(cd go && sh scripts/verify.sh)

# Verify Lua template inside real UniClipboard Engine Lua sandbox
(cd go && go test -race ./e2e/lua/... -v)

# Test init.sh in a temporary copy (do not run directly on the template repo itself)
```

---

## 5. Reference Docs in This Repo

- [`docs/architecture.md`](docs/architecture.md) — Plugin lifecycle, capabilities, and extension patterns
- [`docs/local-integration.md`](docs/local-integration.md) — Testing locally with `unic` / `unicd`
- [`docs/release-and-marketplace.md`](docs/release-and-marketplace.md) — Packaging, checksums, GitHub Releases, and `unic-plugins` marketplace PRs
- [`docs/troubleshooting.md`](docs/troubleshooting.md) — Common startup, handshake, schema, and runtime errors
