# AGENTS.md — Lua Plugin Agent Guide

This repository is an independent UniClipboard (`unic`) Lua sandbox plugin.

## Files

- `spec.toml`: Plugin manifest (`kind = "lua"`, `entry = "main.lua"`, capabilities, actions, i18n, optional `settings_schema` + `settings_sha256`).
- `settings.schema.json`: Portable JSON Schema for Desktop & CLI settings UI.
- `main.lua`: Sandboxed Lua module returning the plugin table.

## Hard Invariants

1. **Manifest ↔ Table parity**: `id`, `version`, `api_version`, `capabilities`, `processor_stage` (if set), and `actions` in `main.lua` MUST match `spec.toml` exactly.
2. **Sandbox constraints**: Do NOT use `os`, `io`, `package`, `require`, `dofile`, `loadfile`, `print`, `debug`, or network APIs — they are stripped from the VM.
3. **Strict `init(host, config)`**: Reject unknown config keys and wrong types with `error("invalid_config")`.
4. **Capability rules**:
   - `process(ctx)` can only call `ctx:add_tag`, `ctx:remove_tag`, `ctx:set_persist`, `ctx:set_sync`, `ctx:set_expire(ms)`, `ctx:notify(msg)`. It cannot rewrite clipboard text.
   - `ctx:set_expire(ms)` accepts a **positive integer in milliseconds** (e.g. `600000` for 10 min), never duration strings.
   - `run_action(ctx)` accepts text only and MUST call `ctx:set_text(s)` **exactly once**.
   - Lua plugins cannot declare `sync_backend` or `enricher`.
5. **Privacy**: Never include clipboard text in `ctx:notify(...)` or error messages.
6. **Schema hash**: If you edit `settings.schema.json`, update `settings_sha256` in `spec.toml` with `shasum -a 256 settings.schema.json`.
