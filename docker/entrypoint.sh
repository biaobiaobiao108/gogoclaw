#!/bin/sh
set -eu

if [ "$#" -eq 0 ]; then
    set -- gateway
fi

case "$1" in
    gateway)
        shift
        if [ ! -f "${HOME}/.gogoclaw/config.json" ]; then
            if [ "${GOGOCLAW_BOOTSTRAP:-0}" = "1" ]; then
                gogoclaw onboard
            fi
            if [ ! -f "${HOME}/.gogoclaw/config.json" ]; then
                echo "error: ${HOME}/.gogoclaw/config.json is missing." >&2
                echo "Set GOGOCLAW_BOOTSTRAP=1 for unattended bootstrap or mount an existing config." >&2
                exit 78
            fi
        fi
        exec gogoclaw gateway "$@"
        ;;
    gogoclaw)
        exec "$@"
        ;;
    gogoclaw-launcher)
        exec "$@"
        ;;
    auth|config|cron|mcp|migrate|model|skills|status|storage|version)
        exec gogoclaw "$@"
        ;;
    *)
        exec "$@"
        ;;
esac
