#!/bin/bash
# Aera Optimize Bridge - Non-invasive NDJSON adapter over Mole's lib/optimize/* catalog & handlers.
# Reuses Mole's exact optimize catalog, whitelist (~/.config/mole/whitelist_optimize),
# outcome tracking, and operations.log auditing.

set -euo pipefail

if [[ "$EUID" -eq 0 ]]; then
    printf '%s\n' 'Refusing root execution; Aera invokes Mole as the regular user.' >&2
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MOLE_ROOT="${AERA_MOLE_ROOT:-$(cd "$SCRIPT_DIR/../.." && pwd)}"

MODE="${1:-}"
shift || true

ACTIONS_FILE=""
ALLOW_SUDO="false"

while [[ $# -gt 0 ]]; do
    case "$1" in
        --actions-file)
            shift
            ACTIONS_FILE="${1:-}"
            ;;
        --allow-sudo)
            ALLOW_SUDO="true"
            ;;
        *)
            printf 'Unknown option: %s\n' "$1" >&2
            exit 1
            ;;
    esac
    shift || true
done

if [[ "$MODE" != "scan" && "$MODE" != "execute" ]]; then
    printf 'Usage: optimize_bridge.sh <scan|execute> [--actions-file PATH] [--allow-sudo]\n' >&2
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

export LC_ALL=C
export LANG=C
export MOLE_CURRENT_COMMAND="optimize"

source "$MOLE_ROOT/lib/core/common.sh"
trap cleanup_temp_files EXIT INT TERM
source "$MOLE_ROOT/lib/core/sudo.sh"
source "$MOLE_ROOT/lib/optimize/diagnostics.sh"
source "$MOLE_ROOT/lib/optimize/maintenance.sh"
source "$MOLE_ROOT/lib/optimize/catalog.sh"
source "$MOLE_ROOT/lib/optimize/tasks.sh"
source "$MOLE_ROOT/lib/manage/whitelist.sh"

load_whitelist "optimize" 2> /dev/null || true

task_requires_sudo() {
    case "$1" in
        network_optimization | network_stack_optimize | disk_permissions_repair | spotlight_index_optimize | periodic_maintenance | disk_verify)
            return 0
            ;;
        *)
            return 1
            ;;
    esac
}

is_optimize_whitelisted() {
    local wl_name="$1"
    local pat
    for pat in "${CURRENT_WHITELIST_PATTERNS[@]+"${CURRENT_WHITELIST_PATTERNS[@]}"}"; do
        [[ "$pat" == "$wl_name" ]] && return 0
    done
    return 1
}

if [[ "$MODE" == "scan" ]]; then
    count=${#MOLE_OPTIMIZE_ACTIONS[@]}
    for ((i = 0; i < count; i++)); do
        action="${MOLE_OPTIMIZE_ACTIONS[i]}"
        title="${MOLE_OPTIMIZE_HEALTH_NAMES[i]}"
        wl_name="${MOLE_OPTIMIZE_WHITELIST_NAMES[i]}"
        desc="${MOLE_OPTIMIZE_DESCRIPTIONS[i]}"
        req_sudo="false"
        task_requires_sudo "$action" && req_sudo="true"
        whitelisted="false"
        is_optimize_whitelisted "$wl_name" && whitelisted="true"
        default_sel="true"
        if [[ "$whitelisted" == "true" || "$req_sudo" == "true" ]]; then
            default_sel="false"
        fi
        emit_event "task" "{\"action\":\"$(json_escape "$action")\",\"name\":\"$(json_escape "$title")\",\"whitelist_name\":\"$(json_escape "$wl_name")\",\"description\":\"$(json_escape "$desc")\",\"requires_sudo\":${req_sudo},\"whitelisted\":${whitelisted},\"default_selected\":${default_sel}}"
    done
    emit_event "summary" "{\"mode\":\"scan\",\"total_tasks\":${count},\"exit_code\":0}"
    exit 0
fi

# Execute mode: run ONLY selected Mole optimize actions.
if [[ -z "$ACTIONS_FILE" || ! -f "$ACTIONS_FILE" ]]; then
    emit_event "summary" '{"mode":"execute","applied":0,"unchanged":0,"skipped":0,"failed":0,"exit_code":0}'
    exit 0
fi

if [[ "${MOLE_DRY_RUN:-0}" == "1" ]]; then
    export MOLE_OPTIMIZE_SUDO_AVAILABLE="true"
elif [[ "$ALLOW_SUDO" == "true" ]] && sudo -n true 2> /dev/null; then
    export MOLE_OPTIMIZE_SUDO_AVAILABLE="true"
else
    export MOLE_OPTIMIZE_SUDO_AVAILABLE="false"
fi

log_operation_session_start "optimize"
optimize_outcomes_reset

while IFS= read -r action || [[ -n "$action" ]]; do
    [[ -n "$action" ]] || continue
    if ! optimize_catalog_index_for "$action" > /dev/null 2>&1; then
        emit_event "log" "{\"level\":\"warn\",\"message\":\"Unknown optimize action skipped: $(json_escape "$action")\"}"
        continue
    fi
    title=$(optimize_catalog_health_name_for "$action" 2> /dev/null || echo "$action")
    emit_event "progress" "{\"action\":\"$(json_escape "$action")\",\"name\":\"$(json_escape "$title")\"}"

    task_out=$(create_temp_file)
    before_len=${#MOLE_OPTIMIZE_RESULT_OUTCOMES[@]}
    execute_optimization "$action" > "$task_out" 2>&1 || true
    after_len=${#MOLE_OPTIMIZE_RESULT_OUTCOMES[@]}
    outcome="unchanged"
    if [[ $after_len -gt $before_len ]]; then
        outcome="${MOLE_OPTIMIZE_RESULT_OUTCOMES[$((after_len - 1))]}"
    fi

    clean_out=$(sed -E $'s/\x1b\\[[0-9;]*[A-Za-z]//g' "$task_out" 2> /dev/null | tr '\n' ' ' | sed 's/  */ /g; s/^ //; s/ $//' || true)
    rm -f "$task_out" 2> /dev/null || true # SAFE: tracked mktemp file
    if [[ -n "$clean_out" ]]; then
        emit_event "log" "{\"level\":\"info\",\"message\":\"$(json_escape "$title"): $(json_escape "$clean_out")\"}"
    fi
    emit_event "result" "{\"action\":\"$(json_escape "$action")\",\"name\":\"$(json_escape "$title")\",\"outcome\":\"$(json_escape "$outcome")\",\"detail\":\"$(json_escape "$clean_out")\"}"
done < "$ACTIONS_FILE"

applied=$(optimize_outcome_count "$MOLE_OPTIMIZE_OUTCOME_APPLIED" 2> /dev/null || echo 0)
unchanged=$(optimize_outcome_count "$MOLE_OPTIMIZE_OUTCOME_UNCHANGED" 2> /dev/null || echo 0)
skipped=$(optimize_outcome_count "$MOLE_OPTIMIZE_OUTCOME_SKIPPED" 2> /dev/null || echo 0)
unavailable=$(optimize_outcome_count "$MOLE_OPTIMIZE_OUTCOME_UNAVAILABLE" 2> /dev/null || echo 0)
attention=$(optimize_outcome_count "$MOLE_OPTIMIZE_OUTCOME_ATTENTION" 2> /dev/null || echo 0)
failed=$(optimize_outcome_count "$MOLE_OPTIMIZE_OUTCOME_FAILED" 2> /dev/null || echo 0)

log_operation_session_end "optimize" "$applied" "0"
emit_event "summary" "{\"mode\":\"execute\",\"applied\":${applied},\"unchanged\":${unchanged},\"skipped\":$((skipped + unavailable)),\"attention\":${attention},\"failed\":${failed},\"exit_code\":0}"
exit 0
