#!/bin/sh
set -eu

SRC_DIR=$(cd "$(dirname "$0")/.." && pwd)
UNIC_HOME="${UNIC_HOME:-$HOME/.unic}"
PLUGIN_ID=$(sed -n 's/^id = "\([^"]*\)"$/\1/p' "$SRC_DIR/spec.toml" | head -n 1)
SLUG=$(printf '%s' "$PLUGIN_ID" | sed 's/.*\.//')

if [ -z "$PLUGIN_ID" ] || [ -z "$SLUG" ]; then
    echo "error: could not parse plugin id from $SRC_DIR/spec.toml" >&2
    exit 1
fi

TARGET_DIR="$UNIC_HOME/plugins/lua/$SLUG"
mkdir -p "$TARGET_DIR"

cp "$SRC_DIR/spec.toml" "$TARGET_DIR/spec.toml"
cp "$SRC_DIR/main.lua" "$TARGET_DIR/main.lua"
if [ -f "$SRC_DIR/settings.schema.json" ]; then
    cp "$SRC_DIR/settings.schema.json" "$TARGET_DIR/settings.schema.json"
fi

echo "Synced Lua plugin ($PLUGIN_ID) to: $TARGET_DIR"
echo ""
echo "Next steps:"
echo "  1. UNIC_HOME=$UNIC_HOME unic plugin list"
echo "  2. UNIC_HOME=$UNIC_HOME unic plugin enable $PLUGIN_ID"
echo "  3. Restart unicd. Afterwards, re-run this script or edit $TARGET_DIR/main.lua to hot-reload."
