package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type jsonConfigTarget struct {
	tool string
	rel  string
}

var aiHookTargets = []jsonConfigTarget{
	{tool: "Claude", rel: ".claude/settings.json"},
	{tool: "Claude", rel: ".claude.json"},
	{tool: "Codex", rel: ".codex/hooks.json"},
	{tool: "Cursor", rel: ".cursor/hooks.json"},
	{tool: "Cursor", rel: ".cursor/mcp.json"},
	{tool: "Gemini", rel: ".gemini/settings.json"},
}

var shellRCTargets = []string{".zshrc", ".zprofile", ".bashrc"}

// Atomic replacement of a symlink would disconnect the user's shared config.
func readHookConfig(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("配置不是普通文件，请检查链接后重新扫描")
	}
	return os.ReadFile(path)
}

func continuesShellCommand(lines []string, i int) bool {
	if i == 0 {
		return false
	}
	prev := strings.TrimSpace(lines[i-1])
	return strings.HasSuffix(prev, "\\") || strings.HasSuffix(prev, "&&") || strings.HasSuffix(prev, "|")
}

// ScanAIHooks performs structured read-only auditing of AI Agent JSON configs & shell rc files.
// Only commands whose explicit filesystem path is verifiably missing (after POSIX quote unescaping
// and shell/interpreter unwrapping) are flagged dead & safe_to_clean.
func ScanAIHooks(homeDir string) []HookEntry {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" {
		return nil
	}

	var entries []HookEntry
	seq := 0

	for _, target := range aiHookTargets {
		fullPath := filepath.Join(homeDir, target.rel)
		raw, err := readHookConfig(fullPath)
		if err != nil {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			continue
		}

		// 1. statusLine check (e.g. Orca / third-party hijacked Claude statusLine)
		if sl, ok := doc["statusLine"]; ok && sl != nil {
			cmd := extractCommandString(sl)
			if cmd != "" {
				bin, state := verifyHookCommand(cmd, homeDir, 0)
				status := "active"
				reason := "自定义 statusLine（目标命令正常）"
				safe := false
				switch state {
				case "missing_path":
					status = "dead"
					safe = true
					reason = "目标文件已不存在：" + shortenDisplayPath(bin, homeDir)
				case "unknown":
					status = "active"
					reason = fmt.Sprintf("命令 %s 由终端环境提供，默认保留", bin)
				default:
					if looksExternalInjection(cmd) {
						status = "external"
						reason = "外部工具注入的 statusLine，请确认是否仍在使用"
					}
				}
				seq++
				entries = append(entries, HookEntry{
					ID:          fmt.Sprintf("hook-%d", seq),
					SafeToClean: safe,
					Tool:        target.tool,
					SourceFile:  fullPath,
					Section:     "statusLine",
					KeyPath:     "statusLine",
					Command:     cmd,
					TargetBin:   bin,
					Status:      status,
					Reason:      reason,
				})
			}
		}

		// 2. hooks map inspection (Claude / Codex / Cursor / Gemini hook structures)
		if hooksObj, ok := doc["hooks"].(map[string]any); ok {
			for eventName, val := range hooksObj {
				cmds := collectHookCommands(val)
				for idx, cmd := range cmds {
					bin, state := verifyHookCommand(cmd, homeDir, 0)
					status := "active"
					reason := "有效钩子（目标程序/脚本正常存在）"
					safe := false
					switch state {
					case "missing_path":
						status = "dead"
						safe = true
						reason = "死钩子 · 目标文件已不存在：" + shortenDisplayPath(bin, homeDir)
					case "unknown":
						status = "active"
						reason = fmt.Sprintf("命令 %s 不在默认 GUI PATH 中（可能由 shell 注入），默认保留", bin)
					default:
						if looksExternalInjection(cmd) {
							status = "external"
							reason = "外部工具注入钩子，请自行确认是否仍在使用"
						}
					}
					seq++
					entries = append(entries, HookEntry{
						ID:          fmt.Sprintf("hook-%d", seq),
						SafeToClean: safe,
						Tool:        target.tool,
						SourceFile:  fullPath,
						Section:     "hooks",
						KeyPath:     fmt.Sprintf("hooks.%s[%d]", eventName, idx),
						Command:     cmd,
						TargetBin:   bin,
						Status:      status,
						Reason:      reason,
					})
				}
			}
		}

		// 3. mcpServers inspection
		if mcpObj, ok := doc["mcpServers"].(map[string]any); ok {
			for srvName, val := range mcpObj {
				cmd := extractCommandString(val)
				if cmd == "" {
					continue
				}
				bin, state := verifyHookCommand(cmd, homeDir, 0)
				status := "active"
				reason := "有效 MCP 服务配置"
				safe := false
				if state == "missing_path" {
					status = "dead"
					safe = true
					reason = "失效 MCP · 目标文件已不存在：" + shortenDisplayPath(bin, homeDir)
				} else if state == "unknown" {
					reason = fmt.Sprintf("MCP 命令 %s 可能位于自定义 PATH 中，默认保留", bin)
				}
				seq++
				entries = append(entries, HookEntry{
					ID:          fmt.Sprintf("hook-%d", seq),
					SafeToClean: safe,
					Tool:        target.tool,
					SourceFile:  fullPath,
					Section:     "mcpServers",
					KeyPath:     "mcpServers." + srvName,
					Command:     cmd,
					TargetBin:   bin,
					Status:      status,
					Reason:      reason,
				})
			}
		}
	}

	// 4. Shell rc dead `source` / `.` lines (strict POSIX quote parsing; skips dynamic $VAR / globs)
	for _, rel := range shellRCTargets {
		fullPath := filepath.Join(homeDir, rel)
		raw, err := readHookConfig(fullPath)
		if err != nil {
			continue
		}
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if !(strings.HasPrefix(trimmed, "source ") || strings.HasPrefix(trimmed, ". ")) {
				continue
			}
			// Cleanup removes the whole line, so only a standalone source is eligible.
			if extractFirstSimpleShellCmd(trimmed) != trimmed || strings.HasSuffix(trimmed, "\\") || continuesShellCommand(lines, i) {
				continue
			}
			words := splitShellWords(trimmed)
			if len(words) != 2 {
				continue
			}
			target := words[1]
			if target == "" || hasDynamicShellExpr(target) {
				continue
			}
			if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "~/") {
				expanded := expandHome(target, homeDir)
				if MissingLocalTarget(expanded) {
					seq++
					entries = append(entries, HookEntry{
						ID:          fmt.Sprintf("hook-%d", seq),
						SafeToClean: true,
						Tool:        "Shell",
						SourceFile:  fullPath,
						Section:     "shell_rc",
						KeyPath:     fmt.Sprintf("line:%d", i+1),
						Command:     trimmed,
						TargetBin:   expanded,
						Status:      "dead",
						Reason:      "Shell 启动脚本引用了已不存在的文件：" + shortenDisplayPath(expanded, homeDir),
						LineNumber:  i + 1,
					})
				}
			}
		}
	}

	return entries
}

// ExtractActiveReferencedPaths collects existing filesystem paths referenced by active AI hooks
// and active LaunchAgents so ScanOrphans never flags live tool directories as orphans.
func ExtractActiveReferencedPaths(hooks []HookEntry, persistence []PersistenceItem) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || !strings.HasPrefix(p, "/") || seen[p] {
			return
		}
		if _, err := os.Stat(p); err == nil {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, h := range hooks {
		if h.Status != "dead" {
			add(h.TargetBin)
		}
	}
	for _, p := range persistence {
		if !p.BinaryMissing {
			add(p.Executable)
		}
	}
	return out
}

// PreviewHookCleanup computes exact before/after diffs without modifying any files on disk.
func PreviewHookCleanup(selected []HookEntry) ([]HookDiffPreview, error) {
	byFile := groupHooksByFile(selected)
	var previews []HookDiffPreview
	for filePath, list := range byFile {
		raw, err := readHookConfig(filePath)
		if err != nil {
			return nil, err
		}
		after, removed, err := computeCleanedContent(filePath, raw, list)
		if err != nil {
			return nil, err
		}
		previews = append(previews, HookDiffPreview{
			SourceFile: filePath,
			Before:     string(raw),
			After:      string(after),
			Removed:    removed,
		})
	}
	return previews, nil
}

// ApplyHookCleanup writes timestamped .aera-bak-<ts> backups before atomically applying removals.
func ApplyHookCleanup(selected []HookEntry) (HookApplyResult, error) {
	byFile := groupHooksByFile(selected)
	res := HookApplyResult{
		Backups: make(map[string]string),
	}
	ts := time.Now().Format("20060102-150405")

	for filePath, list := range byFile {
		raw, err := readHookConfig(filePath)
		if err != nil {
			return res, err
		}
		after, removed, err := computeCleanedContent(filePath, raw, list)
		if err != nil {
			return res, err
		}
		if removed == 0 {
			continue
		}

		backupPath := fmt.Sprintf("%s.aera-bak-%s", filePath, ts)
		info, _ := os.Stat(filePath)
		perm := os.FileMode(0o644)
		if info != nil {
			perm = info.Mode().Perm()
		}
		if err := os.WriteFile(backupPath, raw, perm); err != nil {
			return res, fmt.Errorf("failed writing backup %s: %w", backupPath, err)
		}

		tmpPath := filePath + ".aera-tmp"
		if err := os.WriteFile(tmpPath, after, perm); err != nil {
			return res, err
		}
		if err := os.Rename(tmpPath, filePath); err != nil {
			_ = os.Remove(tmpPath)
			return res, err
		}

		res.UpdatedFiles = append(res.UpdatedFiles, filePath)
		res.Backups[filePath] = backupPath
		res.RemovedCount += removed
	}
	return res, nil
}

// RollbackConfigBackup restores an exact .aera-bak-* backup file over its original config path.
func RollbackConfigBackup(originalPath, backupPath string) error {
	if !strings.Contains(filepath.Base(backupPath), ".aera-bak-") {
		return fmt.Errorf("refusing rollback from non-Aera backup: %s", backupPath)
	}
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		return err
	}
	info, _ := os.Stat(backupPath)
	perm := os.FileMode(0o644)
	if info != nil {
		perm = info.Mode().Perm()
	}
	return os.WriteFile(originalPath, raw, perm)
}

func groupHooksByFile(list []HookEntry) map[string][]HookEntry {
	out := make(map[string][]HookEntry)
	for _, h := range list {
		out[h.SourceFile] = append(out[h.SourceFile], h)
	}
	return out
}

func computeCleanedContent(filePath string, raw []byte, list []HookEntry) ([]byte, int, error) {
	for _, h := range list {
		if h.SafeToClean && !MissingLocalTarget(h.TargetBin) {
			return nil, 0, fmt.Errorf("目标状态已变化，请重新扫描后再清理")
		}
	}
	if !strings.HasSuffix(strings.ToLower(filePath), ".json") {
		dropLines := make(map[int]string)
		for _, h := range list {
			if h.LineNumber > 0 {
				dropLines[h.LineNumber] = h.Command
			}
		}
		lines := strings.Split(string(raw), "\n")
		kept := make([]string, 0, len(lines))
		removed := 0
		for idx, ln := range lines {
			if cmd, ok := dropLines[idx+1]; ok {
				if strings.TrimSpace(ln) != cmd || continuesShellCommand(lines, idx) {
					return nil, 0, fmt.Errorf("配置行已变化，请重新扫描后再清理")
				}
				removed++
				continue
			}
			kept = append(kept, ln)
		}
		return []byte(strings.Join(kept, "\n")), removed, nil
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, 0, err
	}

	removed := 0
	for _, h := range list {
		switch h.Section {
		case "statusLine":
			if v, ok := doc["statusLine"]; ok && extractCommandString(v) == h.Command {
				delete(doc, "statusLine")
				removed++
			}
		case "mcpServers":
			srvName := strings.TrimPrefix(h.KeyPath, "mcpServers.")
			if mcp, ok := doc["mcpServers"].(map[string]any); ok {
				if v, exists := mcp[srvName]; exists && extractCommandString(v) == h.Command {
					delete(mcp, srvName)
					removed++
				}
			}
		case "hooks":
			if hooksObj, ok := doc["hooks"].(map[string]any); ok {
				eventName := strings.TrimPrefix(h.KeyPath, "hooks.")
				if br := strings.Index(eventName, "["); br >= 0 {
					eventName = eventName[:br]
				}
				if val, exists := hooksObj[eventName]; exists {
					cleanedVal, n := pruneCommandFromHookNode(val, h.Command)
					if n > 0 {
						removed += n
						if isEmptyHookNode(cleanedVal) {
							delete(hooksObj, eventName)
						} else {
							hooksObj[eventName] = cleanedVal
						}
					}
				}
			}
		}
	}

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, 0, err
	}
	return append(out, '\n'), removed, nil
}

func pruneCommandFromHookNode(node any, targetCmd string) (any, int) {
	switch x := node.(type) {
	case []any:
		kept := make([]any, 0, len(x))
		removed := 0
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				if c, ok2 := m["command"].(string); ok2 && strings.TrimSpace(c) == targetCmd {
					removed++
					continue
				}
				if inner, ok2 := m["hooks"].([]any); ok2 {
					subKept, subRem := pruneCommandFromHookNode(inner, targetCmd)
					removed += subRem
					if arr, ok3 := subKept.([]any); ok3 && len(arr) > 0 {
						m["hooks"] = arr
						kept = append(kept, m)
					}
					continue
				}
			}
			kept = append(kept, item)
		}
		return kept, removed
	default:
		return node, 0
	}
}

func isEmptyHookNode(node any) bool {
	if arr, ok := node.([]any); ok {
		return len(arr) == 0
	}
	return node == nil
}

func collectHookCommands(node any) []string {
	var cmds []string
	switch x := node.(type) {
	case string:
		if s := strings.TrimSpace(x); s != "" {
			cmds = append(cmds, s)
		}
	case []any:
		for _, item := range x {
			cmds = append(cmds, collectHookCommands(item)...)
		}
	case map[string]any:
		if c, ok := x["command"].(string); ok && strings.TrimSpace(c) != "" {
			cmds = append(cmds, strings.TrimSpace(c))
		}
		if sub, ok := x["hooks"]; ok {
			cmds = append(cmds, collectHookCommands(sub)...)
		}
	}
	return cmds
}

func extractCommandString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		cmd, _ := x["command"].(string)
		cmd = strings.TrimSpace(cmd)
		if args, ok := x["args"].([]any); ok && len(args) > 0 {
			var parts []string
			if cmd != "" {
				parts = append(parts, quoteIfHasSpace(cmd))
			}
			for _, a := range args {
				if s, ok := a.(string); ok {
					parts = append(parts, quoteIfHasSpace(s))
				}
			}
			return strings.Join(parts, " ")
		}
		return cmd
	default:
		return ""
	}
}

func quoteIfHasSpace(s string) string {
	if strings.ContainsAny(s, " \t") && !strings.HasPrefix(s, "'") && !strings.HasPrefix(s, "\"") {
		return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
	}
	return s
}

// splitShellWords parses a single shell command line respecting single quotes, double quotes,
// and backslash escapes, preserving spaces inside quoted paths (e.g. "Application Support").
func splitShellWords(input string) []string {
	var words []string
	var cur strings.Builder
	inToken := false
	inSingle := false
	inDouble := false

	for i := 0; i < len(input); i++ {
		ch := input[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
			inToken = true
			continue
		}
		if inDouble {
			if ch == '"' {
				inDouble = false
			} else if ch == '\\' && i+1 < len(input) {
				next := input[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					i++
				} else {
					cur.WriteByte(ch)
				}
			} else {
				cur.WriteByte(ch)
			}
			inToken = true
			continue
		}

		switch ch {
		case ' ', '\t', '\r', '\n':
			if inToken {
				words = append(words, cur.String())
				cur.Reset()
				inToken = false
			}
		case '\'':
			inSingle = true
			inToken = true
		case '"':
			inDouble = true
			inToken = true
		case '\\':
			if i+1 < len(input) {
				i++
				cur.WriteByte(input[i])
			}
			inToken = true
		default:
			cur.WriteByte(ch)
			inToken = true
		}
	}
	if inSingle || inDouble {
		return nil
	}
	if inToken {
		words = append(words, cur.String())
	}
	return words
}

// extractFirstSimpleShellCmd stops at unquoted shell control operators (&&, ||, ;, |, >, <)
// so inline `sh -c '"..." --flag 2>/dev/null || true'` extracts only the primary executable command.
func extractFirstSimpleShellCmd(snippet string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(snippet); i++ {
		ch := snippet[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			if ch == '"' {
				inDouble = false
			} else if ch == '\\' && i+1 < len(snippet) {
				i++
			}
			continue
		}
		if ch == '\'' {
			inSingle = true
			continue
		}
		if ch == '"' {
			inDouble = true
			continue
		}
		if ch == '\\' && i+1 < len(snippet) {
			i++
			continue
		}
		if ch == ';' || ch == '|' || ch == '&' || ch == '>' || ch == '<' || ch == '\n' {
			return strings.TrimSpace(snippet[:i])
		}
		if ch == '2' && i+1 < len(snippet) && snippet[i+1] == '>' {
			return strings.TrimSpace(snippet[:i])
		}
	}
	return strings.TrimSpace(snippet)
}

func hasDynamicShellExpr(s string) bool {
	return strings.ContainsAny(s, "$`*?{}[]")
}

func isEnvAssignment(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		c := tok[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9' && i > 0) || c == '_') {
			return false
		}
	}
	return true
}

var shellBuiltins = map[string]bool{
	"cd": true, "export": true, "unset": true, "if": true, "[": true, "[[": true,
	"test": true, "eval": true, "exec": true, "true": true, "false": true, ":": true,
	"echo": true, "printf": true, "exit": true, "return": true, "set": true, "trap": true,
	"command": true, "builtin": true, "for": true, "while": true, "case": true,
}

var dynamicPackageRunners = map[string]bool{
	"npx": true, "uvx": true, "bunx": true, "pnpx": true, "uv": true, "npm": true, "pnpm": true, "yarn": true,
}

// verifyHookCommand returns (resolvedTarget, state) where state is:
//   - "ok": verified existing executable / script or dynamic/builtin expression
//   - "missing_path": an explicit concrete filesystem path returned os.IsNotExist
//   - "unknown": bare command name not in extended PATH (never auto-treated as dead!)
func verifyHookCommand(cmd, homeDir string, depth int) (string, string) {
	if depth > 2 || strings.Contains(cmd, "$(") || strings.Contains(cmd, "`") {
		return "", "ok"
	}
	if first := extractFirstSimpleShellCmd(cmd); first != strings.TrimSpace(cmd) {
		// Keep references to live scripts, but a missing first command proves nothing about the rest.
		target, state := verifyHookCommand(first, homeDir, depth+1)
		if state == "missing_path" {
			return target, "unknown"
		}
		return target, state
	}
	words := splitShellWords(cmd)
	if len(words) == 0 {
		return "", "ok"
	}

	// Unwrap leading env assignments and wrapper prefixes (env, nohup, nice, time, command)
	idx := 0
	for idx < len(words) {
		w := words[idx]
		if isEnvAssignment(w) {
			idx++
			continue
		}
		base := filepath.Base(w)
		if base == "env" || base == "nohup" || base == "time" || base == "command" {
			idx++
			for idx < len(words) && strings.HasPrefix(words[idx], "-") {
				idx++
			}
			continue
		}
		break
	}
	if idx >= len(words) {
		return "", "ok"
	}

	first := words[idx]
	args := words[idx+1:]

	if hasDynamicShellExpr(first) {
		return first, "ok"
	}

	// Shell source builtin inside inline script
	if first == "source" || first == "." {
		if len(args) > 0 && !hasDynamicShellExpr(args[0]) && (strings.HasPrefix(args[0], "/") || strings.HasPrefix(args[0], "~/")) {
			exp := expandHome(args[0], homeDir)
			if MissingLocalTarget(exp) {
				return exp, "missing_path"
			}
			return exp, "ok"
		}
		return first, "ok"
	}

	if shellBuiltins[first] {
		return first, "ok"
	}

	// 1. Verify primary binary
	resolvedFirst := first
	if strings.HasPrefix(first, "/") || strings.HasPrefix(first, "~/") {
		exp := expandHome(first, homeDir)
		if MissingLocalTarget(exp) {
			return exp, "missing_path"
		}
		resolvedFirst = exp
	} else {
		p, ok := lookupCommandInExtendedPATH(first, homeDir)
		if !ok {
			return first, "unknown"
		}
		resolvedFirst = p
	}

	base := strings.ToLower(filepath.Base(resolvedFirst))

	// Dynamic package runners (npx / uvx / bunx / uv / npm) resolve packages dynamically
	if dynamicPackageRunners[base] {
		return resolvedFirst, "ok"
	}

	// 2. Shell wrappers: sh / bash / zsh / dash
	if base == "sh" || base == "bash" || base == "zsh" || base == "dash" {
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "--" {
				i++
				if i < len(args) {
					return checkExplicitScriptArg(args[i], homeDir, resolvedFirst)
				}
				return resolvedFirst, "ok"
			}
			if a == "-o" || a == "+o" {
				i++ // skip option value
				continue
			}
			if strings.HasPrefix(a, "-") && len(a) >= 2 && strings.ContainsRune(a[1:], 'c') {
				if i+1 < len(args) {
					inner := strings.TrimSpace(args[i+1])
					if inner == "" {
						return resolvedFirst, "ok"
					}
					return verifyHookCommand(inner, homeDir, depth+1)
				}
				return resolvedFirst, "ok"
			}
			if strings.HasPrefix(a, "-") {
				continue
			}
			return checkExplicitScriptArg(a, homeDir, resolvedFirst)
		}
		return resolvedFirst, "ok"
	}

	// 3. Script interpreters: python*, node, bun, deno, ruby, perl, osascript
	if isScriptInterpreter(base) {
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "--" {
				i++
				if i < len(args) {
					return checkExplicitScriptArg(args[i], homeDir, resolvedFirst)
				}
				return resolvedFirst, "ok"
			}
			// Inline/module execution flags -> no script file to stat
			if a == "-c" || a == "-m" || a == "-e" || a == "--eval" || a == "-p" || a == "--print" {
				return resolvedFirst, "ok"
			}
			// Value-taking flags (skip flag + its value)
			if a == "-r" || a == "--require" || a == "--import" || a == "--loader" ||
				a == "--conditions" || a == "--env-file" || a == "-W" || a == "-X" {
				i++
				continue
			}
			if strings.HasPrefix(a, "-") {
				continue
			}
			// For bun/deno, subcommands like `bun run ...` or `deno run ...` are not file paths
			if (base == "bun" || base == "deno") && !strings.HasPrefix(a, "/") && !strings.HasPrefix(a, "~/") && !strings.HasPrefix(a, ".") {
				continue
			}
			return checkExplicitScriptArg(a, homeDir, resolvedFirst)
		}
		return resolvedFirst, "ok"
	}

	return resolvedFirst, "ok"
}

func checkExplicitScriptArg(arg, homeDir, fallback string) (string, string) {
	if arg == "" || hasDynamicShellExpr(arg) {
		return fallback, "ok"
	}
	if strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "~/") {
		exp := expandHome(arg, homeDir)
		if MissingLocalTarget(exp) {
			return exp, "missing_path"
		}
		return exp, "ok"
	}
	return fallback, "ok"
}

func isScriptInterpreter(base string) bool {
	if base == "python" || base == "python3" || strings.HasPrefix(base, "python3.") ||
		base == "node" || base == "bun" || base == "deno" ||
		base == "ruby" || base == "perl" || base == "osascript" {
		return true
	}
	return false
}

// extendedSearchBinDirs returns PATH + common macOS Homebrew/user/dev binary directories
// so GUI-launched Aera.app resolves tools identically to interactive terminals.
func extendedSearchBinDirs(homeDir string) []string {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	seen := make(map[string]bool)
	var dirs []string
	add := func(d string) {
		if d == "" || seen[d] {
			return
		}
		seen[d] = true
		dirs = append(dirs, d)
	}

	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		add(d)
	}
	for _, d := range []string{
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
		"/usr/local/sbin",
	} {
		add(d)
	}
	if homeDir != "" {
		for _, rel := range []string{
			".local/bin",
			".bun/bin",
			".volta/bin",
			".cargo/bin",
			".npm-global/bin",
			"Library/pnpm",
			"go/bin",
			".pyenv/shims",
			".asdf/shims",
			".mise/shims",
		} {
			add(filepath.Join(homeDir, rel))
		}
		if nvmMatches, err := filepath.Glob(filepath.Join(homeDir, ".nvm", "versions", "node", "*", "bin")); err == nil {
			for _, m := range nvmMatches {
				add(m)
			}
		}
	}
	for _, d := range []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		add(d)
	}
	return dirs
}

func lookupCommandInExtendedPATH(bin, homeDir string) (string, bool) {
	if bin == "" {
		return "", false
	}
	if strings.Contains(bin, "/") {
		exp := expandHome(bin, homeDir)
		if info, err := os.Stat(exp); err == nil && !info.IsDir() {
			return exp, true
		}
		return "", false
	}
	for _, dir := range extendedSearchBinDirs(homeDir) {
		cand := filepath.Join(dir, bin)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand, true
		}
	}
	if p, err := exec.LookPath(bin); err == nil {
		return p, true
	}
	return "", false
}

func looksExternalInjection(cmd string) bool {
	low := strings.ToLower(cmd)
	for _, marker := range []string{"orca", "hermes", "graphflow", "stablyai", "tokscale", "freebuff"} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

func expandHome(p, homeDir string) string {
	if p == "~" {
		return homeDir
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(homeDir, p[2:])
	}
	return p
}

func shortenDisplayPath(p, homeDir string) string {
	if homeDir != "" && strings.HasPrefix(p, homeDir+"/") {
		return "~" + p[len(homeDir):]
	}
	return p
}
