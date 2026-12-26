#!/bin/sh
set -eu

if [ "${APP_ENV:-development}" != "production" ]; then
    exit 0
fi

token=${INTAKE_PROXY_TOKEN:-}
case "$token" in
    replace-with-*)
        echo "INTAKE_PROXY_TOKEN must not use a placeholder in production" >&2
        exit 1
        ;;
esac

if [ "${#token}" -lt 32 ]; then
    echo "INTAKE_PROXY_TOKEN must be configured with at least 32 characters in production" >&2
    exit 1
fi
