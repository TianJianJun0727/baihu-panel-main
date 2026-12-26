#!/usr/bin/env bash
set -eo pipefail

# ============================================================
# 日志样式与格式化输出
# ============================================================
C_RESET="\033[0m"
C_BOLD="\033[1m"
C_CYAN="\033[1;36m"
C_GREEN="\033[1;32m"
C_YELLOW="\033[1;33m"
C_BLUE="\033[1;34m"

log_info() {
    printf "${C_CYAN}[GoBuild]${C_RESET} %s\n" "$*"
}

log_step() {
    printf "\n${C_BLUE}==>${C_RESET} ${C_BOLD}%s${C_RESET}\n" "$*"
}

log_success() {
    printf "${C_GREEN}✔ %s${C_RESET}\n" "$*"
}

log_warn() {
    printf "${C_YELLOW}⚠ %s${C_RESET}\n" "$*"
}

get_file_size() {
    ls -lh "$1" 2>/dev/null | awk '{print $5}' || echo ""
}

# 毫秒级时间戳获取（跨平台兼容 Linux / Git Bash / macOS）
get_timestamp_ms() {
    local ns
    ns=$(date +%s%N 2>/dev/null)
    if [[ "${ns}" =~ ^[0-9]{19}$ ]]; then
        echo "${ns:0:13}"
    else
        echo "$(( $(date +%s) * 1000 ))"
    fi
}

# 智能换算耗时单位（<1s 显示 ms；<1m 显示带1位小数的 s；>=1m 换算为 XmYs；>=1h 换算为 XhYmZs）
format_duration() {
    local start_ms=$1
    local end_ms="${2:-$(get_timestamp_ms)}"
    local ms=$(( end_ms - start_ms ))

    if [ -z "${ms}" ] || [ "${ms}" -le 0 ]; then
        echo "0s"
        return
    fi

    if [ "${ms}" -lt 1000 ]; then
        echo "${ms}ms"
        return
    fi

    local sec=$(( ms / 1000 ))
    local remain_ms=$(( (ms % 1000) / 100 ))

    if [ "${sec}" -lt 60 ]; then
        if [ "${remain_ms}" -gt 0 ]; then
            echo "${sec}.${remain_ms}s"
        else
            echo "${sec}s"
        fi
        return
    fi

    local min=$(( sec / 60 ))
    local rem_sec=$(( sec % 60 ))

    if [ "${min}" -lt 60 ]; then
        if [ "${rem_sec}" -gt 0 ]; then
            echo "${min}m${rem_sec}s"
        else
            echo "${min}m"
        fi
        return
    fi

    local hour=$(( min / 60 ))
    local rem_min=$(( min % 60 ))
    if [ "${rem_sec}" -gt 0 ]; then
        echo "${hour}h${rem_min}m${rem_sec}s"
    elif [ "${rem_min}" -gt 0 ]; then
        echo "${hour}h${rem_min}m"
    else
        echo "${hour}h"
    fi
}

# ============================================================
# 基础路径与版本解析
# ============================================================
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

cd "${ROOT_DIR}"

# 解析版本与构建时间（优先级：外部环境变量 > build-info目录 > git命令 > 默认值）
if [ -z "${VERSION}" ] && [ -f "/build-info/version.txt" ]; then
    VERSION="$(cat /build-info/version.txt)"
fi
if [ -z "${BUILD_TIME}" ] && [ -f "/build-info/build_time.txt" ]; then
    BUILD_TIME="$(cat /build-info/build_time.txt)"
fi

VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo "dev")}"
BUILD_TIME="${BUILD_TIME:-$(TZ='Asia/Shanghai' date '+%Y-%m-%d %H:%M:%S' 2>/dev/null || date '+%Y-%m-%d %H:%M:%S')}"

# 全局禁用 CGO（纯静态编译）
export CGO_ENABLED="${CGO_ENABLED:-0}"

# 基础编译命令（统一剥离路径、禁用 git 嗅探、依赖只读）
GO_BUILD_BASE=(go build -trimpath -buildvcs=false -mod=readonly)

# 常量包路径与 LDFLAGS 分层收拢
PKG_CONST="github.com/engigu/baihu-panel/internal/constant"
BASE_LDFLAGS="-s -w"
COMMON_VERSION_FLAGS="-X '${PKG_CONST}.Version=${VERSION}' -X '${PKG_CONST}.BuildTime=${BUILD_TIME}'"

SERVER_LDFLAGS="${BASE_LDFLAGS} ${COMMON_VERSION_FLAGS}"

# 兼容现有外部引用的变量名
LDFLAGS="${SERVER_LDFLAGS}"

# ============================================================
# 1. 编译主服务端二进制 (baihu)
# ============================================================
build_server() {
    local target_os="${1:-${TARGETOS:-$(go env GOOS)}}"
    local target_arch="${2:-${TARGETARCH:-$(go env GOARCH)}}"
    local output_path="${3:-./baihu}"
    local tags="${4:-${BUILD_TAGS:-}}"
    local arm_version="${5:-${GOARM:-}}"

    log_step "开始编译主服务端程序: ${target_os}/${target_arch}"
    log_info "目标架构 : ${target_os}/${target_arch}"
    log_info "输出路径 : ${output_path}"
    [ -n "${tags}" ] && log_info "编译标签 : -tags '${tags}'"
    [ -n "${arm_version}" ] && log_info "ARM 版本 : GOARM=${arm_version}"

    mkdir -p "$(dirname "${output_path}")"

    log_info "检查依赖模块缓存 (go mod download)..."
    go mod download

    local build_cmd=("${GO_BUILD_BASE[@]}")
    if [ -n "${tags}" ]; then
        build_cmd+=(-tags "${tags}")
    fi
    build_cmd+=(-ldflags="${SERVER_LDFLAGS}" -o "${output_path}" .)

    local start_time
    start_time=$(get_timestamp_ms)

    if [ -n "${arm_version}" ]; then
        GOOS="${target_os}" GOARCH="${target_arch}" GOARM="${arm_version}" "${build_cmd[@]}"
    else
        GOOS="${target_os}" GOARCH="${target_arch}" "${build_cmd[@]}"
    fi

    local duration
    duration=$(format_duration "${start_time}")
    local fsize
    fsize=$(get_file_size "${output_path}")

    log_success "服务端编译完成 -> ${output_path} (大小: ${fsize:-未知}, 耗时: ${duration})"
}

if [ "${1:-server}" != server ]; then echo "Usage: $0 server [os] [arch] [output] [tags]" >&2; exit 1; fi
shift || true
build_server "$@"
