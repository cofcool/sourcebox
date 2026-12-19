#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"

if [ ! -f "$ROOT_DIR/.env" ]; then
    echo "Error: .env not found"
    exit 1
fi

set -a
source "$ROOT_DIR/.env"
set +a

echo "Keystore: $ANDROID_KEYSTORE_FILE"

if [ ! -f "$ANDROID_KEYSTORE_FILE" ]; then
    echo "Error: Keystore file not found"
    exit 1
fi

cd "$ROOT_DIR"

./gradlew --no-daemon :app:assembleRelease "$@"