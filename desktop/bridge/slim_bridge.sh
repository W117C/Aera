#!/bin/bash
# Aera Slim Bridge - Non-invasive NDJSON adapter over Mole's bin/slim.sh.
# Reuses Mole's exact Apple Silicon universal binary detection, clone-verify-swap pipeline,
# signature verification, and Trash backup of originals.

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
    printf 'Usage: slim_bridge.sh <scan|execute> [--paths-file PATH]\n' >&2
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

# Source bin/slim.sh without executing its interactive main().
export MOLE_TEST_MODE=1
# shellcheck source=../../bin/slim.sh
source "$MOLE_ROOT/bin/slim.sh"
unset MOLE_TEST_MODE

preflight_rc=0
slim_preflight 2> /dev/null || preflight_rc=$?
if [[ $preflight_rc -eq $SLIM_EXIT_UNSUPPORTED ]]; then
    emit_event "summary" "{\"mode\":\"${MODE}\",\"supported\":false,\"total_bytes\":0,\"total_apps\":0,\"exit_code\":0}"
    exit 0
elif [[ $preflight_rc -ne 0 ]]; then
    emit_event "log" "{\"level\":\"error\",\"message\":\"Slim preflight failed (rc=${preflight_rc})\"}"
    emit_event "summary" "{\"mode\":\"${MODE}\",\"supported\":true,\"total_bytes\":0,\"total_apps\":0,\"exit_code\":${preflight_rc}}"
    exit 0
fi

collect_rc=0
collect_slim_candidates 2> /dev/null || collect_rc=$?

if [[ "$MODE" == "scan" ]]; then
    if [[ $collect_rc -ne 0 || ${#SLIM_APP_PATHS[@]} -eq 0 ]]; then
        emit_event "summary" '{"mode":"scan","supported":true,"total_bytes":0,"total_apps":0,"exit_code":0}'
        exit 0
    fi

    _SLIM_PS_COMMS=$(ps -axww -o comm= 2> /dev/null || true)
    total_bytes=0
    count=${#SLIM_APP_PATHS[@]}
    for ((i = 0; i < count; i++)); do
        p="${SLIM_APP_PATHS[i]}"
        name="${SLIM_APP_NAMES[i]}"
        bytes="${SLIM_APP_BYTES[i]:-0}"
        team="${SLIM_APP_TEAMS[i]:-}"
        [[ "$bytes" =~ ^[0-9]+$ ]] || bytes=0
        running="false"
        if slim_app_is_running "$p"; then
            running="true"
        fi
        total_bytes=$((total_bytes + bytes))
        emit_event "app" "{\"name\":\"$(json_escape "$name")\",\"path\":\"$(json_escape "$p")\",\"reclaimable_bytes\":${bytes},\"team_id\":\"$(json_escape "$team")\",\"running\":${running}}"
    done
    emit_event "summary" "{\"mode\":\"scan\",\"supported\":true,\"total_bytes\":${total_bytes},\"total_apps\":${count},\"exit_code\":0}"
    exit 0
fi

# Execute mode: slim ONLY user-selected app paths through Mole's verified clone-verify-swap pipeline.
if [[ -z "$PATHS_FILE" || ! -f "$PATHS_FILE" || $collect_rc -ne 0 ]]; then
    emit_event "summary" '{"mode":"execute","supported":true,"slimmed_count":0,"freed_bytes":0,"failed_count":0,"exit_code":0}'
    exit 0
fi

declare -a target_paths=()
while IFS= read -r line || [[ -n "$line" ]]; do
    [[ -n "$line" ]] && target_paths+=("$line")
done < "$PATHS_FILE"

declare -a indices=()
for ((i = 0; i < ${#SLIM_APP_PATHS[@]}; i++)); do
    p="${SLIM_APP_PATHS[i]}"
    for tp in "${target_paths[@]+"${target_paths[@]}"}"; do
        if [[ "$p" == "$tp" ]]; then
            indices+=("$i")
            break
        fi
    done
done

if [[ ${#indices[@]} -eq 0 ]]; then
    emit_event "summary" '{"mode":"execute","supported":true,"slimmed_count":0,"freed_bytes":0,"failed_count":0,"exit_code":0}'
    exit 0
fi

slim_start_operation_session
for idx in "${indices[@]}"; do
    app_name="${SLIM_APP_NAMES[idx]}"
    app_path="${SLIM_APP_PATHS[idx]}"
    bytes="${SLIM_APP_BYTES[idx]:-0}"
    emit_event "progress" "{\"name\":\"$(json_escape "$app_name")\",\"path\":\"$(json_escape "$app_path")\"}"
    if [[ "${MOLE_DRY_RUN:-0}" == "1" ]]; then
        total_slimmed=$((total_slimmed + 1))
        total_freed_bytes=$((total_freed_bytes + bytes))
        SLIM_DONE_NAMES+=("$app_name")
        emit_event "log" "{\"level\":\"info\",\"message\":\"[dry-run] Would slim $(json_escape "$app_name")\"}"
    else
        slim_one_app "$idx" > /dev/null 2>&1 || true
    fi
done
slim_end_operation_session

failed_json=""
for ((i = 0; i < ${#SLIM_FAILED_NAMES[@]}; i++)); do
    [[ -z "$failed_json" ]] || failed_json+=","
    failed_json+="{\"name\":\"$(json_escape "${SLIM_FAILED_NAMES[i]}")\",\"reason\":\"$(json_escape "${SLIM_FAILED_REASONS[i]:-failed}")\"}"
done

emit_event "summary" "{\"mode\":\"execute\",\"supported\":true,\"slimmed_count\":${total_slimmed},\"freed_bytes\":${total_freed_bytes},\"failed_count\":${total_failed},\"failed\":[${failed_json}],\"exit_code\":0}"
exit 0
