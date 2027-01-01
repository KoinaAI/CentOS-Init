#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Keep the whole bootstrap in a function so that curl | bash can reopen the TTY.
bootstrap() {
    set -euo pipefail
    umask 077
    local arch release file digest tmp
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        aarch64|arm64) arch=arm64 ;;
        ppc64le|s390x) arch=$(uname -m) ;;
        *) echo 'CentOS Init 暂不支持此架构' >&2; return 1 ;;
    esac

    release=https://github.com/KoinaAI/CentOS-Init/releases
    if [[ -n ${CENTOS_INIT_VERSION:-} ]]; then
        if [[ ! $CENTOS_INIT_VERSION =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
            echo 'CENTOS_INIT_VERSION 应使用 v主版本.次版本.修订号' >&2
            return 1
        fi
        release="$release/download/$CENTOS_INIT_VERSION"
    else
        release="$release/latest/download"
    fi
    file="centos-init-linux-$arch"
    tmp=$(mktemp -d)
    # shellcheck disable=SC2064
    trap "rm -rf -- $(printf '%q' "$tmp")" EXIT
    cd "$tmp"
    for asset in SHA256SUMS "$file"; do
        curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --connect-timeout 15 \
            -o "$asset" "$release/$asset"
    done
    digest=$(awk -v file="$file" 'NF == 2 && $2 == file {print $1}' SHA256SUMS)
    if [[ ! $digest =~ ^[0-9a-f]{64}$ ]] || ! printf '%s  %s\n' "$digest" "$file" | sha256sum -c - >/dev/null; then
        echo 'SHA-256 校验失败，请重试下载' >&2
        return 1
    fi
    chmod 700 "$file"
    if [[ -t 1 && ! -t 0 ]]; then
        "./$file" "$@" </dev/tty
    else
        "./$file" "$@"
    fi
}

bootstrap "$@"
