#!/bin/bash
# Aera Installer Bridge - Non-invasive NDJSON adapter over Mole's bin/installer.sh.
# Always runs as the invoking regular user and reuses Mole's verified discovery and delete plan.

set -euo pipefail

if [[ "$EUID" -eq 0 ]]; then
    printf '%s\n' 'Refusing root execution; Aera invokes Mole as the regular user.' >&2
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MOLE_ROOT="${AERA_MOLE_ROOT:-$(cd "$SCRIPT_DIR/../.." && pwd)}"

MODE="${1:-}"
shift || true

PATHS_FILE=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --paths-file)
            shift
            PATHS_FILE="${1:-}"
            ;;
        *)
            printf 'Unknown option: %s\n' "$1" >&2
            exit 1
            ;;
    esac
    shift || true
done

if [[ "$MODE" != "scan" && "$MODE" != "execute" ]]; then
    printf 'Usage: installer_bridge.sh <scan|execute> [--paths-file PATH]\n' >&2
    exit 1
fi

json_escape() {
    local s="$1"
    s="${s//\\/\\\\}"
    s="${s//\"/\\\"}"
    s="${s//$'\n'/\\n}"
    s="${s//$'\r'/\\r}"
    s="${s//$'\t'/\\t}"
    printf '%s' "$s"
}

emit_event() {
    printf '{"type":"%s","data":%s}\n' "$1" "$2" >&3
}

exec 3>&1

# Load Mole's installer.sh without executing its interactive main().
export MOLE_TEST_MODE=1
# shellcheck source=../../bin/installer.sh
source "$MOLE_ROOT/bin/installer.sh"
unset MOLE_TEST_MODE

INSTALLER_PATHS=()
INSTALLER_SIZES=()
INSTALLER_SOURCES=()
DISPLAY_NAMES=()

collect_rc=0
collect_installers || collect_rc=$?

if [[ "$MODE" == "scan" ]]; then
    if [[ $collect_rc -eq 1 ]]; then
        emit_event "summary" '{"mode":"scan","total_bytes":0,"total_items":0,"exit_code":0}'
        exit 0
    fi
    if [[ $collect_rc -ne 0 ]]; then
        emit_event "log" "{\"level\":\"warn\",\"message\":\"Installer scan ended with status ${collect_rc}\"}"
        emit_event "summary" "{\"mode\":\"scan\",\"total_bytes\":0,\"total_items\":0,\"exit_code\":${collect_rc}}"
        exit 0
    fi

    total_bytes=0
    count=${#INSTALLER_PATHS[@]}
    for ((i = 0; i < count; i++)); do
        p="${INSTALLER_PATHS[i]}"
        sz="${INSTALLER_SIZES[i]:-0}"
        src="${INSTALLER_SOURCES[i]:-Downloads}"
        [[ "$sz" =~ ^[0-9]+$ ]] || sz=0
        total_bytes=$((total_bytes + sz))
        emit_event "item" "{\"id\":\"inst-$((i + 1))\",\"source\":\"installer\",\"section\":\"Installers\",\"path\":\"$(json_escape "$p")\",\"size_bytes\":${sz},\"size_known\":true,\"count\":1,\"source_label\":\"$(json_escape "$src")\",\"requires_sudo\":false,\"default_selected\":false}"
    done
    emit_event "summary" "{\"mode\":\"scan\",\"total_bytes\":${total_bytes},\"total_items\":${count},\"exit_code\":0}"
    exit 0
fi

# Execute mode: delete only exact paths listed in PATHS_FILE via Mole's verified delete plan.
if [[ -z "$PATHS_FILE" || ! -f "$PATHS_FILE" ]]; then
    emit_event "summary" '{"mode":"execute","freed_bytes":0,"items_cleaned":0,"exit_code":0}'
    exit 0
fi

if [[ $collect_rc -ne 0 ]]; then
    emit_event "summary" "{\"mode\":\"execute\",\"freed_bytes\":0,\"items_cleaned\":0,\"exit_code\":${collect_rc}}"
    exit 0
fi

declare -a target_paths=()
while IFS= read -r line || [[ -n "$line" ]]; do
    [[ -n "$line" ]] && target_paths+=("$line")
done < "$PATHS_FILE"

declare -a selected_indices=()
count=${#INSTALLER_PATHS[@]}
for ((i = 0; i < count; i++)); do
    p="${INSTALLER_PATHS[i]}"
    for tp in "${target_paths[@]+"${target_paths[@]}"}"; do
        if [[ "$p" == "$tp" ]]; then
            selected_indices+=("$i")
            break
        fi
    done
done

if [[ ${#selected_indices[@]} -eq 0 ]]; then
    emit_event "summary" '{"mode":"execute","freed_bytes":0,"items_cleaned":0,"exit_code":0}'
    exit 0
fi

log_operation_session_start "installer"
reset_installer_delete_results
plan_rc=0
build_installer_delete_plan "${selected_indices[@]}" || plan_rc=$?
exec_rc=0
if [[ $plan_rc -eq 0 ]]; then
    execute_installer_delete_plan || exec_rc=$?
else
    exec_rc=$plan_rc
fi
freed_bytes="${total_deleted_bytes:-0}"
[[ "$freed_bytes" =~ ^[0-9]+$ ]] || freed_bytes=0
items_cleaned="${total_deleted_count:-0}"
[[ "$items_cleaned" =~ ^[0-9]+$ ]] || items_cleaned=0
log_operation_session_end "installer" "$items_cleaned" "$((freed_bytes / 1024))"

emit_event "summary" "{\"mode\":\"execute\",\"freed_bytes\":${freed_bytes},\"items_cleaned\":${items_cleaned},\"exit_code\":${exec_rc}}"
exit "$exec_rc"
