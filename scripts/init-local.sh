#!/bin/sh
# Local Compose bootstrap for macOS and Linux. Keep existing secrets on restart.
set -euC
cd "$(dirname "$0")/.."
case "$#:${1-}" in
    0:) dir=.secrets/dev ;;
    1:--verify) dir=.secrets ;;
    *) echo "Usage: sh scripts/init-local.sh [--verify]" >&2; exit 2 ;;
esac
command -v openssl >/dev/null || { echo 'OpenSSL is required' >&2; exit 1; }
umask 077
mkdir -p "$dir"
# File-backed Compose secrets are bind mounts. Allow container service users
# to read the mounted files while keeping the host directory private.
umask 022
if [ -f "$dir/mysql-root" ] || [ -f "$dir/mysql-client.cnf" ]; then
    if ! [ -s "$dir/mysql-root" ] || ! [ -s "$dir/mysql-client.cnf" ]; then
        echo 'Incomplete MySQL secret pair. Restore the original files before continuing.' >&2
        exit 1
    fi
else
    root=$(openssl rand -hex 32)
    printf '%s' "$root" > "$dir/mysql-root"
    printf '[client]\nuser=root\npassword=%s\nprotocol=socket\n' "$root" > "$dir/mysql-client.cnf"
fi
for name in mysql-app jwt store-id store-key; do
    if [ -s "$dir/$name" ]; then continue; fi
    size=32
    if [ "$name" = store-id ]; then size=16; fi
    value=$(openssl rand -hex "$size")
    printf '%s' "$value" > "$dir/$name"
done
