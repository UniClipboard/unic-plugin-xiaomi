#!/bin/sh
set -eu

usage() {
    cat <<'EOF'
Usage:
  ./scripts/init.sh --lang <go|lua> --id <namespace.slug> --slug <slug> --name "<Display Name>" [--module <go-module>]

Examples:
  ./scripts/init.sh --lang go  --id acme.jsonfmt --slug jsonfmt --name "JSON Formatter" --module github.com/acme/unic-plugin-jsonfmt
  ./scripts/init.sh --lang lua --id acme.jsonfmt --slug jsonfmt --name "JSON Formatter"

What this script does:
  1. Validates plugin ID and slug against UniClipboard naming conventions.
  2. Promotes go/ or lua/ to the repository root and removes the unused template.
  3. Replaces starter placeholders (ID, slug, binary name, Go module path, display name).
  4. Removes this bootstrap script so your repository is ready for development.
EOF
}

LANG_CHOICE=""
PLUGIN_ID=""
SLUG=""
DISPLAY_NAME=""
GO_MODULE=""

while [ "$#" -gt 0 ]; do
    case "$1" in
        --lang)   LANG_CHOICE="${2:-}"; shift 2 ;;
        --id)     PLUGIN_ID="${2:-}"; shift 2 ;;
        --slug)   SLUG="${2:-}"; shift 2 ;;
        --name)   DISPLAY_NAME="${2:-}"; shift 2 ;;
        --module) GO_MODULE="${2:-}"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "error: unknown argument: $1" >&2; usage; exit 2 ;;
    esac
done

if [ -z "$LANG_CHOICE" ] || [ -z "$PLUGIN_ID" ] || [ -z "$SLUG" ] || [ -z "$DISPLAY_NAME" ]; then
    echo "error: --lang, --id, --slug, and --name are required." >&2
    usage
    exit 2
fi

if [ "$LANG_CHOICE" != "go" ] && [ "$LANG_CHOICE" != "lua" ]; then
    echo "error: --lang must be 'go' or 'lua'." >&2
    exit 2
fi

if [ "$LANG_CHOICE" = "go" ] && [ -z "$GO_MODULE" ]; then
    echo "error: --module is required when --lang go (e.g. github.com/yourname/unic-plugin-$SLUG)." >&2
    exit 2
fi

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

if [ ! -d "$ROOT/$LANG_CHOICE" ]; then
    echo "error: template directory '$LANG_CHOICE/' not found. Has init.sh already been run?" >&2
    exit 1
fi

python3 - "$ROOT" "$LANG_CHOICE" "$PLUGIN_ID" "$SLUG" "$DISPLAY_NAME" "$GO_MODULE" <<'PY'
import pathlib
import re
import shutil
import sys

root = pathlib.Path(sys.argv[1])
lang, plugin_id, slug, display_name, go_module = sys.argv[2:]

id_re = re.compile(r"^[a-z][a-z0-9]*(\.[a-z][a-z0-9_-]*)+$")
slug_re = re.compile(r"^[a-z][a-z0-9-]{0,31}$")

if not id_re.match(plugin_id) or len(plugin_id.encode("utf-8")) > 128:
    sys.exit(f"error: invalid plugin id {plugin_id!r}; expected [a-z][a-z0-9]*(\\.[a-z][a-z0-9_-]*)+")
if plugin_id.startswith("builtin."):
    sys.exit("error: builtin.* IDs are reserved for official built-in plugins")
if not slug_re.match(slug):
    sys.exit(f"error: invalid slug {slug!r}; expected lowercase [a-z][a-z0-9-]{{0,31}}")

def replace_in_file(path: pathlib.Path, pairs: list[tuple[str, str]]) -> None:
    text = path.read_text(encoding="utf-8")
    for old, new in pairs:
        text = text.replace(old, new)
    path.write_text(text, encoding="utf-8")

def move_tree_contents(src: pathlib.Path, dst: pathlib.Path) -> None:
    for item in src.iterdir():
        target = dst / item.name
        if target.exists():
            if target.is_dir():
                shutil.rmtree(target)
            else:
                target.unlink()
        shutil.move(str(item), str(target))

# Remove template-level CI and bootstrap script before promoting language files.
template_ci = root / ".github"
if template_ci.exists():
    shutil.rmtree(template_ci)

if lang == "go":
    src = root / "go"
    # Remove template-only Lua verification test before promotion.
    lua_e2e = src / "e2e" / "lua"
    if lua_e2e.exists():
        shutil.rmtree(lua_e2e)
    shutil.rmtree(root / "lua", ignore_errors=True)
    # Remove root bootstrap scripts/ before moving go/scripts/ into place.
    shutil.rmtree(root / "scripts", ignore_errors=True)
    move_tree_contents(src, root)
    shutil.rmtree(src, ignore_errors=True)

    # Rename cmd/unic-plugin-starter -> cmd/unic-plugin-<slug>
    old_cmd = root / "cmd" / "unic-plugin-starter"
    new_cmd = root / "cmd" / f"unic-plugin-{slug}"
    if old_cmd.exists() and old_cmd != new_cmd:
        shutil.move(str(old_cmd), str(new_cmd))

    replacements = [
        ("github.com/UniClipboard/unic-plugin-template/go", go_module),
        ("unic-plugin-starter", f"unic-plugin-{slug}"),
        ("example.starter", plugin_id),
        ("Starter Plugin", display_name),
        ("插件入门模板", display_name),
        ("starter:todo", f"{slug}:todo"),
    ]
    for p in root.rglob("*"):
        if p.is_file() and ".git" not in p.parts and p.suffix in {".go", ".mod", ".toml", ".json", ".md", ".sh", ".yml", ""}:
            if p.name == "go.sum":
                continue
            try:
                replace_in_file(p, replacements)
            except UnicodeDecodeError:
                pass
else:
    src = root / "lua"
    shutil.rmtree(root / "go", ignore_errors=True)
    shutil.rmtree(root / "scripts", ignore_errors=True)
    move_tree_contents(src, root)
    shutil.rmtree(src, ignore_errors=True)

    replacements = [
        ("example.starter-lua", plugin_id),
        ("Starter Plugin (Lua)", display_name),
        ("插件入门模板（Lua）", display_name),
        ("starter:todo", f"{slug}:todo"),
    ]
    for p in root.rglob("*"):
        if p.is_file() and ".git" not in p.parts and p.suffix in {".lua", ".toml", ".json", ".md", ".sh"}:
            try:
                replace_in_file(p, replacements)
            except UnicodeDecodeError:
                pass

# Re-compute settings_sha256 in spec.toml if settings.schema.json exists.
schema_path = root / "settings.schema.json"
spec_path = root / "spec.toml"
if schema_path.exists() and spec_path.exists():
    import hashlib
    digest = hashlib.sha256(schema_path.read_bytes()).hexdigest()
    spec_text = spec_path.read_text(encoding="utf-8")
    spec_text = re.sub(
        r'(?m)^settings_sha256\s*=\s*"[^"]+"',
        f'settings_sha256 = "{digest}"',
        spec_text,
    )
    spec_path.write_text(spec_text, encoding="utf-8")

print(f"Initialized {lang} plugin '{plugin_id}' ({display_name}) at {root}")
PY

if [ "$LANG_CHOICE" = "go" ]; then
    echo ""
    echo "Regenerating settings.schema.json and verifying..."
    GOWORK=off go generate ./... >/dev/null
    digest=$(python3 -c 'import hashlib, pathlib; print(hashlib.sha256(pathlib.Path("settings.schema.json").read_bytes()).hexdigest())')
    python3 - "$digest" <<'PY'
import pathlib, re, sys
p = pathlib.Path("spec.toml")
p.write_text(re.sub(r'(?m)^settings_sha256\s*=\s*"[^"]+"', f'settings_sha256 = "{sys.argv[1]}"', p.read_text()), encoding="utf-8")
PY
    echo "Done! Next step: run 'sh scripts/verify.sh'"
else
    echo ""
    echo "Done! Next step: run 'sh scripts/link-local.sh' to test locally in unic."
fi
