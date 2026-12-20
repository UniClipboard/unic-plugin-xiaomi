# AGENTS.md — Go Plugin Agent Guide

This repository is an independent UniClipboard (`unic`) external Go plugin.

## Architecture & Layering

- `cmd/<binary>/main.go`: Thin entrypoint only (`plugin.Serve(...)`). No business logic.
- `config.go` + `cmd/schema/main.go` + `settings.schema.json`: Single source of truth for config and UI schema.
- `plugin.go`: SDK adapter (`Spec`, `Init`, `Start`, `Close`, `Process`, `Run`, etc.).
- `internal/`: Pure domain logic with zero RPC/Engine coupling.
- `e2e/process/plugin_test.go`: Real subprocess RPC E2E harness against `engine.Engine`.

## Hard Invariants

1. **Manifest ↔ Spec parity**: `spec.toml` and `Plugin.Spec()` MUST match on `id`, `version`, `api_version`, `capabilities`, `processor_stage`, `actions`, and `settings_sha256`.
2. **Schema regeneration**: After any edit to `config.go`, run `go generate ./...` (`make schema`), copy the printed SHA-256 into `spec.toml`'s `settings_sha256`, and run `sh scripts/verify.sh`.
3. **Never print to stdout**: `stdout` carries binary RPC frames; printing to `stdout` corrupts the protocol. `stderr` is discarded by the host.
4. **Privacy**: Never log, return, or notify clipboard content, filenames, credentials, or tokens.
5. **Timeouts & lifecycle**: `Init` must not perform network I/O and must reject unknown config keys (`plugin.ErrInvalidConfig`). `Process` defaults to a **200ms** timeout — keep it bounded and offline. `Run` (Action) must call `c.SetText(...)` **exactly once**.
6. **Pinned SDK replace**: Keep `replace github.com/uniclipboard/unic => github.com/UniClipboard/UniClipboard v0.0.0-...` pinned to a remote revision. Never commit local filesystem paths.

## Verification

Always run before finishing changes:

```sh
sh scripts/verify.sh
```
