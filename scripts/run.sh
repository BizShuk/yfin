#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
config_root="${XDG_CONFIG_HOME:-${HOME}/.config}/yfin"
tmp_root="${YFIN_TMP_DIR:-${repo_root}/tmp}"

mkdir -p "${config_root}/data" "${config_root}/logs" "${tmp_root}"

if [[ ! -f "${config_root}/settings.json" ]]; then
    cp "${repo_root}/config/example/settings.example.json" "${config_root}/settings.json"
fi

if [[ ! -f "${config_root}/.env" ]]; then
    cp "${repo_root}/config/example/.env.example" "${config_root}/.env"
    chmod 600 "${config_root}/.env"
fi

ln -sfn "${config_root}" "${tmp_root}/config"

printf 'yfin config ready: %s\n' "${config_root}"
