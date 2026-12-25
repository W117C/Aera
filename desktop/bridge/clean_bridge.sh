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
EXCLUDE_FILE=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --include-system)
            INCLUDE_SYSTEM=true
            ;;
        --exclude-file)
            shift
            EXCLUDE_FILE="${1:-}"
            ;;
        *)
            printf 'Unknown option: %s\n' "$1" >&2
            exit 1
            ;;
    esac
    shift || true
done

if [[ "$MODE" != "scan" && "$MODE" != "execute" ]]; then
    printf 'Usage: clean_bridge.sh <scan|execute> [--include-system] [--exclude-file PATH]\n' >&2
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

# Load temporary per-run exclusions (items unchecked in Aera UI) into memory only.
if [[ -n "$EXCLUDE_FILE" && -f "$EXCLUDE_FILE" ]]; then
    while IFS= read -r excl || [[ -n "$excl" ]]; do
        [[ -z "$excl" || "$excl" == \#* ]] && continue
        if [[ "$excl" == "~" ]]; then
            excl="$HOME"
        elif [[ "$excl" == "~/"* ]]; then
            excl="$HOME/${excl#~/}"
        fi
        WHITELIST_PATTERNS+=("$excl")
    done < "$EXCLUDE_FILE"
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

if [[ "$MODE" == "scan" ]]; then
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
            case "$path" in
                /var/folders/* | /private/var/folders/*)
                    req_sudo="false"
                    ;;
                /Library/* | /private/var/* | /var/* | /System/*)
                    req_sudo="true"
                    ;;
            esac
            if [[ "$section" == *"System"* || "$section" == *"Orphaned system"* ]]; then
                req_sudo="true"
            fi
            emit_event "item" "{\"id\":\"clean-${item_idx}\",\"section\":\"$(json_escape "$section")\",\"path\":\"$(json_escape "$path")\",\"size_bytes\":${size_bytes},\"size_known\":${known_bool},\"count\":${count},\"covered_by\":\"$(json_escape "$covered_by")\",\"requires_sudo\":${req_sudo},\"default_selected\":true}"
        done < <(emit_deduplicated_dry_run_ledger)
    fi

    total_bytes=$(( ${total_size_cleaned:-0} * 1024 ))
    partial_bool="false"
    [[ "${DRY_RUN_TOTAL_PARTIAL:-false}" == "true" ]] && partial_bool="true"
    sys_bool="false"
    [[ "$SYSTEM_PREVIEW_INCLUDED" == "true" ]] && sys_bool="true"

    emit_event "summary" "{\"mode\":\"scan\",\"total_bytes\":${total_bytes},\"total_items\":${files_cleaned:-0},\"categories\":${total_items:-0},\"partial\":${partial_bool},\"system_included\":${sys_bool},\"exit_code\":${cleanup_rc}}"
else
    freed_bytes=$(( ${total_size_cleaned:-0} * 1024 ))
    sys_bool="false"
    [[ "$SYSTEM_CLEAN" == "true" ]] && sys_bool="true"
    dry_bool="false"
    [[ "$DRY_RUN" == "true" ]] && dry_bool="true"

    emit_event "summary" "{\"mode\":\"execute\",\"freed_bytes\":${freed_bytes},\"items_cleaned\":${files_cleaned:-0},\"categories\":${total_items:-0},\"system_included\":${sys_bool},\"dry_run\":${dry_bool},\"exit_code\":${cleanup_rc}}"
fi

exit "$cleanup_rc"
