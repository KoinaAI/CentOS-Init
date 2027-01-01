#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Embedded by engine.go. Run one task per Bash process with positional arguments.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 022

fail() {
    printf '%s\n' "$*" >&2
    exit 1
}

# Stage each configuration next to its target. Keep a separate copy for rollback.
backup_dir=$3
config=
staged=
backup=
changed=false
rollback() {
    local status=${1:-$?}
    if [[ $changed == true ]]; then
        if [[ -n $backup ]]; then
            cp -a -- "$backup" "$staged" && mv -f -- "$staged" "$config"
        else
            rm -f -- "$config"
        fi
        echo "已回退配置 $config" >&2
    fi
    if [[ -n $staged ]]; then rm -f -- "$staged"; fi
    exit "$status"
}
trap rollback EXIT

stage_config() {
    config=$1
    [[ ! -L $config ]] || fail "配置路径是符号链接，请手动检查 $config"
    staged=$(mktemp "$config.XXXXXXXX")
    if [[ -f $config ]]; then
        cp -a -- "$config" "$staged"
    else
        chmod 0644 "$staged"
    fi
}

apply_config() {
    if [[ -f $config ]]; then
        cmp -s "$config" "$staged" && return 0
        backup="$backup_dir/$(basename "$config")"
        cp -a -- "$config" "$backup"
    fi
    changed=true
    mv -f -- "$staged" "$config"
    if command -v restorecon >/dev/null; then restorecon "$config"; fi
}

set_mirror() {
    local root
    case "$1" in
        '清华 TUNA') root=https://mirrors.tuna.tsinghua.edu.cn/centos-stream ;;
        '阿里云') root=https://mirrors.aliyun.com/centos-stream ;;
        'CentOS 官方') root=https://mirror.stream.centos.org ;;
        *) fail '未知镜像源' ;;
    esac
    stage_config /etc/yum.repos.d/centos.repo
    awk -v root="$root" '
        BEGIN { names["[baseos]"]="BaseOS"; names["[appstream]"]="AppStream"; names["[crb]"]="CRB" }
        /^\[/ { section=$0 }
        section in names && /^(baseurl|metalink|mirrorlist)=/ {
            if (!written[section]++) print "baseurl=" root "/10-stream/" names[section] "/$basearch/os/"
            next
        }
        {print}
        END {if (!written["[baseos]"] || !written["[appstream]"]) exit 1}
    ' "$config" > "$staged" || fail '请检查 CentOS 官方仓库配置'
    apply_config
    dnf -q --refresh --disablerepo='*' --enablerepo=baseos,appstream \
        --setopt=baseos.skip_if_unavailable=false --setopt=appstream.skip_if_unavailable=false makecache
}

create_swap() {
    local size free
    case "$1" in
        '1 GiB'|'2 GiB'|'4 GiB'|'8 GiB'|'16 GiB') size=${1%% *} ;;
        *) fail '无效的 Swap 大小' ;;
    esac
    local active
    active=$(swapon --show=NAME --noheadings)
    if [[ -n $active ]]; then
        echo '检测到活动 Swap，已跳过'
        exit 77
    fi
    if [[ -e /swapfile || -L /swapfile ]] || grep -Eq '^\s*/swapfile\s' /etc/fstab; then
        fail '/swapfile 或挂载记录已存在，请检查后重试'
    fi
    free=$(df -Pm / | awk 'NR==2 {print $4}')
    (( free >= size * 1024 + 1024 )) || fail '根分区空间不足，需要额外预留 1 GiB'
    stage_config /etc/fstab
    printf '\n/swapfile none swap defaults 0 0\n' >> "$staged"
    umask 077
    # Exclusive creation prevents overwriting a pre-existing file.
    (set -C; : > /swapfile)
    trap 'status=$?; rm -f /swapfile; rollback "$status"' EXIT
    dd if=/dev/zero of=/swapfile bs=1M count="$((size * 1024))" status=none
    mkswap /swapfile
    apply_config
    swapon /swapfile
    trap rollback EXIT
    changed=false
    systemctl daemon-reload
}

configure_bbr() {
    if ! grep -qw bbr /proc/sys/net/ipv4/tcp_available_congestion_control; then modprobe tcp_bbr; fi
    grep -qw bbr /proc/sys/net/ipv4/tcp_available_congestion_control || fail '内核缺少 BBR 支持'
    local previous
    previous=$(sysctl -n net.core.default_qdisc)
    stage_config /etc/sysctl.d/90-centos-init-bbr.conf
    printf 'net.core.default_qdisc = fq\nnet.ipv4.tcp_congestion_control = bbr\n' > "$staged"
    apply_config
    if ! sysctl -p "$config"; then
        sysctl -w "net.core.default_qdisc=$previous"
        fail '应用 BBR 失败'
    fi
}

configure_ssh() {
    systemctl is-active --quiet sshd || fail '请先启动 sshd'
    sshd -t
    stage_config /etc/ssh/sshd_config.d/00-centos-init.conf
    cat > "$staged" <<'SSHD'
PermitEmptyPasswords no
LoginGraceTime 60
MaxAuthTries 4
X11Forwarding no
SSHD
    apply_config
    sshd -t
    local effective
    effective=$(sshd -T)
    for setting in 'permitemptypasswords no' 'logingracetime 60' 'maxauthtries 4' 'x11forwarding no'; do
        grep -Fqx "$setting" <<< "$effective" || fail "现有 SSH 配置覆盖了 $setting"
    done
    systemctl reload sshd
}

configure_firewall() {
    systemctl is-active --quiet firewalld || fail '请先确认网络区域并启动 firewalld'
    local zone ports port service
    zone=$(firewall-cmd --get-default-zone)
    ports=$(sshd -T | awk '$1=="port" {print $2}')
    [[ -n $ports ]] || fail '无法读取 SSH 端口'
    echo "firewalld 默认区域 $zone"
    for port in $ports; do
        firewall-cmd --zone="$zone" --add-port="$port/tcp"
        firewall-cmd --permanent --zone="$zone" --add-port="$port/tcp"
    done
    if [[ $1 == 'SSH + HTTP/HTTPS' ]]; then
        for service in http https; do
            firewall-cmd --zone="$zone" --add-service="$service"
            firewall-cmd --permanent --zone="$zone" --add-service="$service"
        done
    fi
}

install_docker() {
    local repo=/etc/yum.repos.d/docker-ce.repo
    if [[ ! -e $repo ]]; then
        stage_config "$repo"
        cat > "$staged" <<'DOCKER'
[docker-ce-stable]
name=Docker CE Stable - $basearch
baseurl=https://download.docker.com/linux/centos/10/$basearch/stable
enabled=1
gpgcheck=1
gpgkey=https://download.docker.com/linux/centos/gpg
DOCKER
        apply_config
    fi
    dnf -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
    changed=false
    systemctl enable --now docker
    docker compose version
}

case "$1" in
    mirror) set_mirror "$2" ;;
    upgrade) dnf -y --refresh upgrade ;;
    tools) dnf -y install git vim-enhanced jq tar unzip rsync bash-completion ;;
    hostname) hostnamectl set-hostname "$2" ;;
    timezone) timedatectl set-timezone "$2" ;;
    chrony)
        dnf -y install chrony
        systemctl enable --now chronyd
        systemctl is-active chronyd
        ;;
    swap) create_swap "$2" ;;
    bbr) configure_bbr ;;
    ssh) configure_ssh ;;
    firewall) configure_firewall "$2" ;;
    docker) install_docker ;;
    nginx)
        dnf -y install nginx
        nginx -t
        systemctl enable --now nginx
        ;;
    *) fail '未知的初始化任务' ;;
esac
changed=false
