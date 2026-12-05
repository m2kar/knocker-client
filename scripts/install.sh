#!/bin/sh
set -eu

repo=https://github.com/m2kar/knocker-client
bin_dir=/usr/local/bin
bin=$bin_dir/knocker-client
config=/etc/knocker-client/config.json
unit=KnockerClient.service
stage=
stopped=false
replaced=false
had_binary=false
systemd=false

fail() { printf '%s\n' "$*" >&2; exit 1; }

service_command() {
    if "$systemd"; then
        systemctl "$1" "$unit"
    else
        "$bin" "$1"
    fi
}

cleanup() {
    result=$?
    trap - 0
    if "$stopped"; then
        if "$replaced" && "$had_binary"; then
            mv -f "$stage/previous" "$bin" || printf '%s\n' "无法恢复旧版程序，请检查 $bin。" >&2
        fi
        service_command start || printf '%s\n' "后台服务未恢复，请检查服务日志。" >&2
    fi
    if [ -n "$stage" ]; then rm -rf "$stage"; fi
    exit "$result"
}

download() {
    if command -v curl >/dev/null 2>&1; then
        curl --proto '=https' --proto-redir '=https' -fsSL -o "$2" "$1" && return
    fi
    if command -v wget >/dev/null 2>&1; then
        wget -q -O "$2" "$1" && return
    fi
    fail "下载失败：$1。私有仓库可先下载产物，再使用 --asset-dir。"
}

checksum() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1"
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1"
    else
        fail "需要 sha256sum 或 shasum 来校验安装文件。"
    fi
}

detect_service() {
    load_state=
    if command -v systemctl >/dev/null 2>&1; then
        load_state=$(systemctl show --property=LoadState --value "$unit" 2>/dev/null) || load_state=
        if [ -n "$load_state" ] && [ "$load_state" != not-found ]; then
            systemd=true
        fi
    fi
}

service_is_running() {
    if "$systemd"; then
        systemctl is-active --quiet "$unit"
    elif [ -x "$bin" ]; then
        status=$("$bin" status 2>/dev/null) || return 1
        case "$status" in 运行中*) return 0 ;; esac
        return 1
    else
        return 1
    fi
}

uninstall() {
    if [ -x "$bin" ]; then
        "$bin" uninstall
    elif "$systemd"; then
        fragment=$(systemctl show --property=FragmentPath --value "$unit")
        [ "$fragment" = "/etc/systemd/system/$unit" ] || fail "无法确认服务文件归属：$fragment"
        systemctl disable --now "$unit"
        rm -f "$fragment"
        systemctl daemon-reload
    fi
    rm -f "$bin"
    printf '已卸载 Knocker Client。配置保留在 %s。\n' "$config"
    printf '%s\n' '如需删除配置和状态：sudo rm -f /etc/knocker-client/config.json /etc/knocker-client/state.json'
}

main() {
    release=latest
    asset_dir=
    remove=false
    while [ "$#" -gt 0 ]; do
        case "$1" in
            --version)
                [ "$#" -ge 2 ] || fail "--version 需要 vX.Y.Z"
                printf '%s\n' "$2" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail "无效版本：$2"
                release=$2
                shift 2 ;;
            --asset-dir)
                [ "$#" -ge 2 ] && [ -n "$2" ] || fail "--asset-dir 需要目录路径"
                asset_dir=$2
                shift 2 ;;
            --uninstall) remove=true; shift ;;
            -h|--help)
                printf '%s\n' '用法：install.sh [--version vX.Y.Z] [--asset-dir 路径] [--uninstall]'
                return ;;
            *) fail "未知参数：$1" ;;
        esac
    done

    [ "$(uname -s)" = Linux ] || fail "此安装脚本仅支持 Linux。"
    [ "$(id -u)" = 0 ] || fail "请用 sudo 或 root 运行。"
    detect_service
    if "$remove"; then uninstall; return; fi

    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        aarch64|arm64) arch=arm64 ;;
        *) fail "不支持的处理器架构：$(uname -m)" ;;
    esac
    name=knocker-client-linux-$arch
    mkdir -p "$bin_dir"
    umask 077
    stage=$(mktemp -d "$bin_dir/.knocker-client.XXXXXX")
    trap cleanup 0
    trap 'exit 1' HUP INT TERM

    if [ -n "$asset_dir" ]; then
        cp "$asset_dir/$name" "$stage/$name"
        cp "$asset_dir/checksums.txt" "$stage/checksums.txt"
    else
        case "$release" in
            latest) base=$repo/releases/latest/download ;;
            *) base=$repo/releases/download/$release ;;
        esac
        download "$base/$name" "$stage/$name"
        download "$base/checksums.txt" "$stage/checksums.txt"
    fi
    expected=$(awk -v name="$name" '$2 == name || $2 == "*" name { hash = $1; count++ } END { if (count != 1 || length(hash) != 64 || hash ~ /[^0-9A-Fa-f]/) exit 1; print tolower(hash) }' "$stage/checksums.txt") ||
        fail "SHA-256 清单缺少唯一有效的 $name 校验项。"
    actual=$(checksum "$stage/$name")
    [ "${actual%% *}" = "$expected" ] || fail "SHA-256 校验失败，安装未更改。"
    install -m 0755 "$stage/$name" "$stage/new"

    if [ -f "$bin" ]; then
        cp -p "$bin" "$stage/previous"
        had_binary=true
    fi
    if service_is_running; then
        service_command stop
        stopped=true
    fi
    mv -f "$stage/new" "$bin"
    replaced=true
    if "$stopped"; then
        service_command start || fail "新版后台服务启动失败，正在恢复原版本。"
        stopped=false
        "$bin" status || :
    fi
    printf '已安装 %s。\n' "$("$bin" --version)"
    if [ ! -f "$config" ]; then
        printf '%s\n' '运行 sudo knocker-client 配置账号并按提示安装后台服务。'
    fi
}

main "$@"
