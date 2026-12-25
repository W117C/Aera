#!/bin/bash
# Aera Uninstall Bridge - Non-invasive NDJSON adapter over Mole's bin/uninstall.sh.
# Always runs as the invoking regular user; reuses Mole's app discovery, leftover scan,
# own-identifier/holdback safety rules, Brew cask support, config-ref scan, and mole_delete.

set -euo pipefail

if [[ "$EUID" -eq 0 ]]; then
    printf '%s\n' 'Refusing root execution; Aera invokes Mole as the regular user.' >&2
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MOLE_ROOT="${AERA_MOLE_ROOT:-$(cd "$SCRIPT_DIR/../.." && pwd)}"

MODE="${1:-}"
shift || true

APP_PATH=""
BUNDLE_ID=""
APP_NAME=""
PATHS_FILE=""
DELETE_MODE="trash"
BREW_CASK=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --app-path)
            shift
            APP_PATH="${1:-}"
            ;;
        --bundle-id)
            shift
            BUNDLE_ID="${1:-}"
            ;;
        --app-name)
            shift
            APP_NAME="${1:-}"
            ;;
        --paths-file)
            shift
            PATHS_FILE="${1:-}"
            ;;
        --mode)
            shift
            DELETE_MODE="${1:-trash}"
            ;;
        --brew-cask)
            shift
            BREW_CASK="${1:-}"
            ;;
        *)
            printf 'Unknown option: %s\n' "$1" >&2
            exit 1
            ;;
    esac
    shift || true
done

if [[ "$MODE" != "list" && "$MODE" != "inspect" && "$MODE" != "execute" ]]; then
    printf 'Usage: uninstall_bridge.sh <list|inspect|execute> [options]\n' >&2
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

# Source bin/uninstall.sh safely (guarded by BASH_SOURCE != $0 at bottom)
# shellcheck source=../../bin/uninstall.sh
source "$MOLE_ROOT/bin/uninstall.sh"

# Override cleanup trap so bridge controls session logging cleanly
trap 'cleanup_temp_files' EXIT INT TERM

if [[ "$MODE" == "list" ]]; then
    apps_file=""
    if ! apps_file=$(scan_applications 2> /dev/null) || [[ -z "$apps_file" || ! -f "$apps_file" ]]; then
        emit_event "summary" '{"mode":"list","total_apps":0,"exit_code":0}'
        exit 0
    fi
    rm -f "${apps_file}.inventory" 2> /dev/null || true # SAFE: sidecar file from scan_applications

    count=0
    while IFS='|' read -r epoch app_path app_name bundle_id size_display last_used size_kb; do
        [[ -n "$app_path" && -e "$app_path" ]] || continue
        [[ "$epoch" =~ ^[0-9]+$ ]] || epoch=0
        [[ "$size_kb" =~ ^[0-9]+$ ]] || size_kb=0
        size_bytes=$((size_kb * 1024))
        count=$((count + 1))
        emit_event "app" "{\"name\":\"$(json_escape "$app_name")\",\"path\":\"$(json_escape "$app_path")\",\"bundle_id\":\"$(json_escape "$bundle_id")\",\"size_bytes\":${size_bytes},\"size_display\":\"$(json_escape "$size_display")\",\"last_used\":\"$(json_escape "$last_used")\",\"last_used_epoch\":${epoch}}"
    done < "$apps_file"

    rm -f "$apps_file" 2> /dev/null || true # SAFE: temp index file from scan_applications
    emit_event "summary" "{\"mode\":\"list\",\"total_apps\":${count},\"exit_code\":0}"
    exit 0
fi

if [[ "$MODE" == "inspect" ]]; then
    if [[ -z "$APP_PATH" || ! -e "$APP_PATH" ]]; then
        emit_event "summary" '{"mode":"inspect","exit_code":1}'
        exit 1
    fi
    [[ -n "$APP_NAME" ]] || APP_NAME="$(basename "$APP_PATH" .app)"
    if [[ -z "$BUNDLE_ID" && -f "$APP_PATH/Contents/Info.plist" ]]; then
        BUNDLE_ID=$(defaults read "$APP_PATH/Contents/Info.plist" CFBundleIdentifier 2> /dev/null || echo "unknown")
    fi

    # Check if running
    is_running="false"
    if pgrep -f "$APP_PATH/Contents/" > /dev/null 2>&1; then
        is_running="true"
    fi

    # Check Brew cask ownership
    brew_cask=""
    if declare -f get_brew_cask_name > /dev/null 2>&1; then
        brew_cask=$(get_brew_cask_name "$APP_PATH" 2> /dev/null || true)
    fi

    # App bundle itself
    app_kb=$(get_path_size_kb "$APP_PATH" 2> /dev/null || echo 0)
    [[ "$app_kb" =~ ^[0-9]+$ ]] || app_kb=0
    app_bytes=$((app_kb * 1024))
    app_sudo="false"
    app_parent="${APP_PATH%/*}"
    if [[ ! -w "$app_parent" || ! -w "$APP_PATH" ]]; then
        app_sudo="true"
    fi

    emit_event "leftover" "{\"id\":\"bundle-0\",\"kind\":\"bundle\",\"path\":\"$(json_escape "$APP_PATH")\",\"size_bytes\":${app_bytes},\"requires_sudo\":${app_sudo},\"default_selected\":true}"

    # Embedded helper bundle IDs for Mole's own-identifier classification
    embedded=""
    if declare -f _mole_uninstall_embedded_bundle_ids > /dev/null 2>&1 && [[ -n "$BUNDLE_ID" && "$BUNDLE_ID" != "unknown" ]]; then
        embedded=$(_mole_uninstall_embedded_bundle_ids "$APP_PATH" "$BUNDLE_ID" 2> /dev/null || true)
    fi

    idx=0
    user_files=$(find_app_files "$BUNDLE_ID" "$APP_NAME" "$APP_PATH" 2> /dev/null || true)
    if [[ -n "$user_files" ]]; then
        while IFS= read -r p; do
            [[ -n "$p" && -e "$p" && "$p" != "$APP_PATH" ]] || continue
            kb=$(get_path_size_kb "$p" 2> /dev/null || echo 0)
            [[ "$kb" =~ ^[0-9]+$ ]] || kb=0
            bytes=$((kb * 1024))

            kind="personal"
            default_sel="false"
            if _uninstall_disposable_leftover "$p" 2> /dev/null; then
                kind="leftover"
                default_sel="true"
            elif _uninstall_own_identifier_data "$p" "$BUNDLE_ID" "$embedded" 2> /dev/null; then
                kind="leftover"
                if _uninstall_data_preselect_holdback "$p" 2> /dev/null; then
                    kind="personal"
                    default_sel="false"
                else
                    default_sel="true"
                fi
            fi

            idx=$((idx + 1))
            emit_event "leftover" "{\"id\":\"user-${idx}\",\"kind\":\"${kind}\",\"path\":\"$(json_escape "$p")\",\"size_bytes\":${bytes},\"requires_sudo\":false,\"default_selected\":${default_sel}}"
        done <<< "$user_files"
    fi

    sys_files=$(find_app_system_files "$BUNDLE_ID" "$APP_NAME" "$APP_PATH" 2> /dev/null || true)
    if [[ -n "$sys_files" ]]; then
        while IFS= read -r p; do
            [[ -n "$p" && -e "$p" && "$p" != "$APP_PATH" ]] || continue
            kb=$(get_path_size_kb "$p" 2> /dev/null || echo 0)
            [[ "$kb" =~ ^[0-9]+$ ]] || kb=0
            bytes=$((kb * 1024))
            idx=$((idx + 1))
            emit_event "leftover" "{\"id\":\"sys-${idx}\",\"kind\":\"system\",\"path\":\"$(json_escape "$p")\",\"size_bytes\":${bytes},\"requires_sudo\":true,\"default_selected\":false}"
        done <<< "$sys_files"
    fi

    # Scan read-only configuration references mentioning this app
    refs_json=""
    if declare -f _uninstall_scan_configuration_references > /dev/null 2>&1; then
        refs_raw=$(_uninstall_scan_configuration_references "$APP_PATH" 2> /dev/null || true)
        if [[ -n "$refs_raw" ]]; then
            while IFS= read -r ref_line; do
                [[ -n "$ref_line" ]] || continue
                [[ -z "$refs_json" ]] || refs_json+=","
                refs_json+="\"$(json_escape "$ref_line")\""
            done <<< "$refs_raw"
        fi
    fi

    emit_event "meta" "{\"name\":\"$(json_escape "$APP_NAME")\",\"path\":\"$(json_escape "$APP_PATH")\",\"bundle_id\":\"$(json_escape "$BUNDLE_ID")\",\"running\":${is_running},\"brew_cask\":\"$(json_escape "$brew_cask")\",\"config_refs\":[${refs_json}]}"
    emit_event "summary" "{\"mode\":\"inspect\",\"total_items\":$((idx + 1)),\"exit_code\":0}"
    exit 0
fi

# Execute mode: remove ONLY exact user-confirmed paths via Mole's verified deletion path.
if [[ -z "$PATHS_FILE" || ! -f "$PATHS_FILE" ]]; then
    emit_event "summary" '{"mode":"execute","freed_bytes":0,"items_removed":0,"failed_count":0,"exit_code":0}'
    exit 0
fi

export MOLE_CURRENT_COMMAND="uninstall"
log_operation_session_start "uninstall"

if [[ "$DELETE_MODE" != "permanent" ]]; then
    DELETE_MODE="trash"
fi

# Gracefully terminate running app before removal (unless dry-run)
if [[ "${MOLE_DRY_RUN:-0}" != "1" && -n "$APP_PATH" && -d "$APP_PATH" ]]; then
    if pgrep -f "$APP_PATH/Contents/" > /dev/null 2>&1; then
        emit_event "log" "{\"level\":\"info\",\"message\":\"Quitting running app $(json_escape "$APP_NAME")\"}"
        if [[ -n "$BUNDLE_ID" && "$BUNDLE_ID" != "unknown" ]]; then
            osascript -e "tell application id \"$BUNDLE_ID\" to quit" > /dev/null 2>&1 || true
            sleep 1
        fi
        pkill -f "$APP_PATH/Contents/" > /dev/null 2>&1 || true
        sleep 0.4
    fi
fi

removed_count=0
failed_count=0
freed_kb=0
app_bundle_selected=false

declare -a selected_paths=()
while IFS= read -r p || [[ -n "$p" ]]; do
    [[ -n "$p" ]] || continue
    [[ "$p" == "$APP_PATH" ]] && app_bundle_selected=true
    selected_paths+=("$p")
done < "$PATHS_FILE"

# If Brew-managed and user selected the app bundle, run brew uninstall --cask first (non-dry-run)
if [[ "$app_bundle_selected" == "true" && -n "$BREW_CASK" && "${MOLE_DRY_RUN:-0}" != "1" ]]; then
    if declare -f brew_uninstall_cask > /dev/null 2>&1; then
        emit_event "log" "{\"level\":\"info\",\"message\":\"Running Homebrew cask uninstall for $(json_escape "$BREW_CASK")\"}"
        brew_uninstall_cask "$BREW_CASK" "$APP_PATH" > /dev/null 2>&1 || true
    fi
fi

for p in "${selected_paths[@]+"${selected_paths[@]}"}"; do
    [[ -e "$p" || -L "$p" ]] || continue
    if should_protect_path "$p" 2> /dev/null; then
        emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped protected path: $(json_escape "$p")\"}"
        continue
    fi
    kb=$(get_path_size_kb "$p" 2> /dev/null || echo 0)
    [[ "$kb" =~ ^[0-9]+$ ]] || kb=0

    if [[ "${MOLE_DRY_RUN:-0}" == "1" ]]; then
        removed_count=$((removed_count + 1))
        freed_kb=$((freed_kb + kb))
        emit_event "log" "{\"level\":\"info\",\"message\":\"[dry-run] Would remove $(json_escape "$p")\"}"
        continue
    fi

    needs_sudo=false
    parent_dir="${p%/*}"
    if [[ ! -w "$parent_dir" || "$p" == /Library/* || "$p" == /private/* ]]; then
        needs_sudo=true
    fi

    rm_rc=0
    if [[ "$needs_sudo" == "true" ]]; then
        if sudo -n true 2> /dev/null; then
            safe_sudo_remove "$p" > /dev/null 2>&1 || rm_rc=$?
        else
            rm_rc=1
            emit_event "log" "{\"level\":\"warn\",\"message\":\"Skipped admin path (no sudo session): $(json_escape "$p")\"}"
        fi
    else
        MOLE_DELETE_MODE="$DELETE_MODE" mole_delete "$p" true > /dev/null 2>&1 || rm_rc=$?
    fi

    if [[ $rm_rc -eq 0 ]]; then
        removed_count=$((removed_count + 1))
        freed_kb=$((freed_kb + kb))
    else
        failed_count=$((failed_count + 1))
        emit_event "log" "{\"level\":\"warn\",\"message\":\"Could not remove: $(json_escape "$p")\"}"
    fi
done

# Post-uninstall read-only configuration reference check
refs_json=""
if [[ "${MOLE_DRY_RUN:-0}" != "1" && -n "$APP_PATH" ]] && declare -f _uninstall_scan_configuration_references > /dev/null 2>&1; then
    refs_raw=$(_uninstall_scan_configuration_references "$APP_PATH" 2> /dev/null || true)
    if [[ -n "$refs_raw" ]]; then
        while IFS= read -r ref_line; do
            [[ -n "$ref_line" ]] || continue
            [[ -z "$refs_json" ]] || refs_json+=","
            refs_json+="\"$(json_escape "$ref_line")\""
        done <<< "$refs_raw"
    fi
fi

log_operation_session_end "uninstall" "$removed_count" "$freed_kb"
freed_bytes=$((freed_kb * 1024))
emit_event "summary" "{\"mode\":\"execute\",\"freed_bytes\":${freed_bytes},\"items_removed\":${removed_count},\"failed_count\":${failed_count},\"config_refs\":[${refs_json}],\"exit_code\":0}"
exit 0
