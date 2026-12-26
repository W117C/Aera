#!/bin/bash
# Aera Purge Bridge - Non-invasive NDJSON adapter over Mole's lib/clean/project.sh.
# Reuses Mole's exact project discovery, protection guards, age heuristics, and safe_remove sink.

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
    printf 'Usage: purge_bridge.sh <scan|execute> [--paths-file PATH]\n' >&2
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

export MOLE_SKIP_MAIN=1
export MOLE_CURRENT_COMMAND="purge"
# shellcheck source=../../bin/purge.sh
source "$MOLE_ROOT/bin/purge.sh"
unset MOLE_SKIP_MAIN

if [[ "$MODE" == "scan" ]]; then
    export MOLE_DRY_RUN=1
    stats_dir="${XDG_CACHE_HOME:-$HOME/.cache}/mole"
    ensure_user_dir "$stats_dir"
    ensure_user_file "$stats_dir/purge_scanning"
    : > "$stats_dir/purge_scanning"
    tmp_results=$(create_temp_file)
    item_idx=0
    total_bytes=0
    partial_bool=false
    [[ ${PURGE_DISCOVERY_STATUS:-0} -eq 0 ]] || partial_bool=true

    for root in "${PURGE_SEARCH_PATHS[@]+"${PURGE_SEARCH_PATHS[@]}"}"; do
        [[ -d "$root" ]] || continue
        emit_event "log" "{\"level\":\"info\",\"message\":\"Scanning project artifacts in $(json_escape "$root")\"}"
        scan_out=$(create_temp_file)
        scan_rc=0
        scan_purge_targets "$root" "$scan_out" "${scan_out}.verified" "$root" < /dev/null || scan_rc=$?
        if [[ $scan_rc -ne 0 ]]; then
            partial_bool=true
        elif [[ -s "$scan_out" ]]; then
            cat "$scan_out" >> "$tmp_results"
        fi
        rm -f "$scan_out" "${scan_out}.verified" "${scan_out}.verified.probes" 2> /dev/null || true # SAFE: tracked mktemp files
        [[ $scan_rc -lt 128 ]] || break
    done
    rm -f "$stats_dir/purge_scanning" 2> /dev/null || true # SAFE: scan sentinel file
    [[ ${scan_rc:-0} -lt 128 ]] || exit "$scan_rc"

    if [[ -s "$tmp_results" ]]; then
        sorted_results=$(create_temp_file)
        LC_ALL=C sort -u "$tmp_results" > "$sorted_results"

        while IFS= read -r artifact_path; do
            [[ -n "$artifact_path" && -d "$artifact_path" && ! -L "$artifact_path" ]] || continue
            if is_path_whitelisted "$artifact_path" 2> /dev/null; then
                continue
            fi
            if is_protected_purge_artifact "$artifact_path" 2> /dev/null; then
                continue
            fi

            size_kb=0
            size_known="true"
            if size_kb=$(get_dir_size_kb "$artifact_path" 2> /dev/null); then
                [[ "$size_kb" =~ ^[0-9]+$ ]] || {
                    size_kb=0
                    size_known="false"
                }
            else
                size_kb=0
                size_known="false"
            fi
            size_bytes=$((size_kb * 1024))
            [[ "$size_known" == "true" && "$size_bytes" -eq 0 ]] && continue

            recent="false"
            default_sel="true"
            age_label=">7d"
            if is_recently_modified "$artifact_path" 2> /dev/null; then
                recent="true"
                default_sel="false"
                age_label="<7d"
            fi

            project_dir="${artifact_path%/*}"
            project_name="${project_dir##*/}"
            artifact_name="${artifact_path##*/}"

            item_idx=$((item_idx + 1))
            total_bytes=$((total_bytes + size_bytes))
            emit_event "item" "{\"id\":\"purge-${item_idx}\",\"source\":\"purge\",\"section\":\"Project artifacts\",\"path\":\"$(json_escape "$artifact_path")\",\"project_path\":\"$(json_escape "$project_dir")\",\"project_name\":\"$(json_escape "$project_name")\",\"artifact_name\":\"$(json_escape "$artifact_name")\",\"size_bytes\":${size_bytes},\"size_known\":${size_known},\"count\":1,\"recent\":${recent},\"age_label\":\"$(json_escape "$age_label")\",\"requires_sudo\":false,\"default_selected\":${default_sel}}"
        done < "$sorted_results"
        rm -f "$sorted_results" 2> /dev/null || true # SAFE: tracked mktemp file
    fi

    rm -f "$tmp_results" 2> /dev/null || true # SAFE: tracked mktemp file
    emit_event "summary" "{\"mode\":\"scan\",\"total_bytes\":${total_bytes},\"total_items\":${item_idx},\"partial\":${partial_bool},\"exit_code\":0}"
    exit 0
fi

# Execute mode: safely remove only user-confirmed artifact paths through Mole's safe_remove.
if [[ -z "$PATHS_FILE" || ! -f "$PATHS_FILE" ]]; then
    emit_event "summary" '{"mode":"execute","freed_bytes":0,"items_cleaned":0,"exit_code":0}'
    exit 0
fi

log_operation_session_start "purge"
cleaned_count=0
freed_kb=0

while IFS= read -r artifact_path || [[ -n "$artifact_path" ]]; do
    [[ -n "$artifact_path" && -d "$artifact_path" && ! -L "$artifact_path" ]] || continue
    if is_path_whitelisted "$artifact_path" 2> /dev/null; then
        emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped whitelisted artifact: $(json_escape "$artifact_path")\"}"
        continue
    fi
    if is_protected_purge_artifact "$artifact_path" 2> /dev/null; then
        emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped protected artifact: $(json_escape "$artifact_path")\"}"
        continue
    fi
    size_kb=$(get_dir_size_kb "$artifact_path" 2> /dev/null || echo 0)
    [[ "$size_kb" =~ ^[0-9]+$ ]] || size_kb=0
    if [[ "${MOLE_DRY_RUN:-0}" == "1" ]]; then
        cleaned_count=$((cleaned_count + 1))
        freed_kb=$((freed_kb + size_kb))
    else
        if safe_remove "$artifact_path" true; then
            cleaned_count=$((cleaned_count + 1))
            freed_kb=$((freed_kb + size_kb))
        fi
    fi
done < "$PATHS_FILE"

log_operation_session_end "purge" "$cleaned_count" "$freed_kb"
freed_bytes=$((freed_kb * 1024))
emit_event "summary" "{\"mode\":\"execute\",\"freed_bytes\":${freed_bytes},\"items_cleaned\":${cleaned_count},\"exit_code\":0}"
exit 0
