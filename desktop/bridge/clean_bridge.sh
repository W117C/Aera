#!/bin/bash
# Aera Clean Bridge - Non-invasive structured NDJSON adapter over Mole's bin/clean.sh.
# Always runs as the invoking regular user (never root) and preserves 100% of Mole's
# safety guards, whitelist protections, and operations.log audit ledger.

set -euo pipefail

if [[ "$EUID" -eq 0 ]]; then
    printf '%s\n' 'Refusing root execution; Aera invokes Mole as the regular user.' >&2
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MOLE_ROOT="${AERA_MOLE_ROOT:-$(cd "$SCRIPT_DIR/../.." && pwd)}"

MODE="${1:-}"
shift || true

INCLUDE_SYSTEM=false
PATHS_FILE=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --include-system)
            INCLUDE_SYSTEM=true
            ;;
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
    printf 'Usage: clean_bridge.sh <scan|execute> [--include-system] [--paths-file PATH]\n' >&2
    exit 1
fi

# Pure-Bash JSON string escaper (zero external runtime dependency).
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
    local ev_type="$1"
    local ev_data="$2"
    printf '{"type":"%s","data":%s}\n' "$ev_type" "$ev_data" >&3
}

# Save structured NDJSON stream on FD 3; keep normal Mole output flowing to stdout
# so Aera's runner forwards it cleanly into the Live Log Drawer.
exec 3>&1

if [[ "$MODE" == "scan" ]]; then
    export MOLE_DRY_RUN=1
fi

# Source Mole's clean command without running its interactive main().
# shellcheck source=../../bin/clean.sh
source "$MOLE_ROOT/bin/clean.sh"

# Restore clean state flags explicitly.
if [[ "$MODE" == "scan" ]]; then
    DRY_RUN=true
    export MOLE_DRY_RUN=1
elif [[ "${MOLE_DRY_RUN:-0}" == "1" ]]; then
    DRY_RUN=true
else
    DRY_RUN=false
fi

# Helper: determine whether a path requires root/sudo deletion.
is_system_clean_path() {
    case "$1" in
        /var/folders/* | /private/var/folders/*)
            return 1
            ;;
        /Library/* | /private/var/* | /var/* | /System/*)
            return 0
            ;;
        *)
            return 1
            ;;
    esac
}

# Execute mode NEVER runs broad perform_cleanup(); it ONLY deletes the exact user-confirmed,
# safety-guard-verified paths listed in --paths-file (allowlist only, zero surprise side effects).
if [[ "$MODE" == "execute" ]]; then
    if [[ -z "$PATHS_FILE" || ! -f "$PATHS_FILE" ]]; then
        emit_event "log" '{"level":"error","message":"Refusing execute without explicit --paths-file allowlist."}'
        emit_event "summary" '{"mode":"execute","freed_bytes":0,"items_cleaned":0,"failed_count":0,"system_included":false,"dry_run":false,"exit_code":1}'
        exit 1
    fi

    if [[ "$INCLUDE_SYSTEM" == "true" ]]; then
        if adopt_sudo_session; then
            SYSTEM_CLEAN=true
        else
            SYSTEM_CLEAN=false
            emit_event "log" '{"level":"warn","message":"Admin session unavailable; refusing all system-level paths."}'
        fi
    else
        SYSTEM_CLEAN=false
    fi

    if declare -f log_operation_session_start > /dev/null 2>&1; then
        log_operation_session_start "clean" || true
    fi

    cleaned_count=0
    failed_count=0
    freed_kb=0

    while IFS= read -r target_path || [[ -n "$target_path" ]]; do
        [[ -n "$target_path" ]] || continue
        if [[ "$target_path" != /* ]]; then
            failed_count=$((failed_count + 1))
            continue
        fi
        if [[ -L "$target_path" ]]; then
            emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped symlink: $(json_escape "$target_path")\"}"
            failed_count=$((failed_count + 1))
            continue
        fi
        if [[ ! -e "$target_path" ]]; then
            continue
        fi
        if declare -f is_path_whitelisted > /dev/null 2>&1 && is_path_whitelisted "$target_path" 2> /dev/null; then
            emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped whitelisted path: $(json_escape "$target_path")\"}"
            failed_count=$((failed_count + 1))
            continue
        fi

        needs_sudo=false
        if is_system_clean_path "$target_path"; then
            needs_sudo=true
            if [[ "$SYSTEM_CLEAN" != "true" ]]; then
                emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped unauthorized system path: $(json_escape "$target_path")\"}"
                failed_count=$((failed_count + 1))
                continue
            fi
        fi

        size_kb=0
        if declare -f get_path_size_kb > /dev/null 2>&1; then
            size_kb=$(get_path_size_kb "$target_path" 2> /dev/null || echo 0)
        else
            size_kb=$(du -sk "$target_path" 2> /dev/null | awk '{print $1}' || echo 0)
        fi
        [[ "$size_kb" =~ ^[0-9]+$ ]] || size_kb=0

        if [[ "$DRY_RUN" == "true" ]]; then
            cleaned_count=$((cleaned_count + 1))
            freed_kb=$((freed_kb + size_kb))
            continue
        fi

        rm_ok=false
        if [[ "$needs_sudo" == "true" ]]; then
            if safe_sudo_remove "$target_path" "$size_kb"; then
                rm_ok=true
            fi
        else
            if safe_remove "$target_path" true "$size_kb"; then
                rm_ok=true
            fi
        fi

        if [[ "$rm_ok" == "true" ]]; then
            cleaned_count=$((cleaned_count + 1))
            freed_kb=$((freed_kb + size_kb))
        else
            failed_count=$((failed_count + 1))
        fi
    done < "$PATHS_FILE"

    if declare -f log_operation_session_end > /dev/null 2>&1; then
        log_operation_session_end "clean" "$cleaned_count" "$freed_kb" || true
    fi

    freed_bytes=$((freed_kb * 1024))
    sys_bool="false"
    [[ "$SYSTEM_CLEAN" == "true" ]] && sys_bool="true"
    dry_bool="false"
    [[ "$DRY_RUN" == "true" ]] && dry_bool="true"

    emit_event "summary" "{\"mode\":\"execute\",\"freed_bytes\":${freed_bytes},\"items_cleaned\":${cleaned_count},\"failed_count\":${failed_count},\"categories\":1,\"system_included\":${sys_bool},\"dry_run\":${dry_bool},\"exit_code\":0}"
    exit 0
fi

# Wrap start_section to emit structured progress events as each Mole section begins.
_aera_orig_start_section() { :; }
if declare -f start_section > /dev/null 2>&1; then
    eval "$(declare -f start_section | sed '1s/^start_section/_aera_orig_start_section/')"
fi

AERA_SECTION_INDEX=0
start_section() {
    local title="$1"
    AERA_SECTION_INDEX=$((AERA_SECTION_INDEX + 1))
    emit_event "section" "{\"index\":${AERA_SECTION_INDEX},\"name\":\"$(json_escape "$title")\"}"
    _aera_orig_start_section "$title"
}

# Ensure write access check matches bin/clean.sh main().
refuse_cleanup_without_write_access || exit 1

start_cleanup

# Honor explicit system-clean toggle from Aera UI (and only when sudo session is active).
if [[ "$INCLUDE_SYSTEM" == "true" ]]; then
    if adopt_sudo_session; then
        SYSTEM_CLEAN=true
    else
        SYSTEM_CLEAN=false
        emit_event "log" '{"level":"warn","message":"Admin session unavailable; skipping system-level items."}'
    fi
else
    SYSTEM_CLEAN=false
fi

# Keep system preview note clear in scan mode.
SYSTEM_PREVIEW_INCLUDED="$SYSTEM_CLEAN"

cleanup_rc=0
perform_cleanup || cleanup_rc=$?

item_idx=0
if [[ -n "${CLEAN_PREVIEW_LEDGER_FILE:-}" && -f "$CLEAN_PREVIEW_LEDGER_FILE" ]]; then
    while IFS= read -r -d '' identity &&
        IFS= read -r -d '' size_kb &&
        IFS= read -r -d '' count &&
        IFS= read -r -d '' size_known &&
        IFS= read -r -d '' section &&
        IFS= read -r -d '' path &&
        IFS= read -r -d '' covered_by; do
        item_idx=$((item_idx + 1))
        [[ "$size_kb" =~ ^[0-9]+$ ]] || size_kb=0
        [[ "$count" =~ ^[0-9]+$ && "$count" -gt 0 ]] || count=1
        size_bytes=$((size_kb * 1024))
        known_bool="false"
        [[ "$size_known" == "true" ]] && known_bool="true"
        req_sudo="false"
        if is_system_clean_path "$path"; then
            req_sudo="true"
        fi
        if [[ "$section" == *"System"* || "$section" == *"Orphaned system"* ]]; then
            req_sudo="true"
        fi
        emit_event "item" "{\"id\":\"clean-${item_idx}\",\"section\":\"$(json_escape "$section")\",\"path\":\"$(json_escape "$path")\",\"size_bytes\":${size_bytes},\"size_known\":${known_bool},\"count\":${count},\"covered_by\":\"$(json_escape "$covered_by")\",\"requires_sudo\":${req_sudo},\"default_selected\":true}"
    done < <(emit_deduplicated_dry_run_ledger)
fi

total_bytes=$((${total_size_cleaned:-0} * 1024))
partial_bool="false"
[[ "${DRY_RUN_TOTAL_PARTIAL:-false}" == "true" || ${MOLE_CLEAN_SIZING_TIMEOUTS:-0} -gt 0 ]] && partial_bool="true"
sys_bool="false"
[[ "$SYSTEM_PREVIEW_INCLUDED" == "true" ]] && sys_bool="true"

emit_event "summary" "{\"mode\":\"scan\",\"total_bytes\":${total_bytes},\"total_items\":${files_cleaned:-0},\"categories\":${total_items:-0},\"partial\":${partial_bool},\"system_included\":${sys_bool},\"exit_code\":${cleanup_rc}}"

exit "$cleanup_rc"
