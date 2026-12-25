package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ScanGlobalCLIs aggregates globally installed tools across npm -g, pnpm -g, uv tool,
// and ~/.local/bin in pure Go (no slow Node.js/uv subprocess forks!), linking any ~/.<tool> data directory.
func ScanGlobalCLIs(ctx context.Context, homeDir string) []GlobalCLITool {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}

	var tools []GlobalCLITool
	seq := 0

	// 1. Pure-Go npm global packages (~3ms instead of ~1.5s Node.js spawn)
	for _, t := range scanNpmGlobalFast(ctx, homeDir) {
		seq++
		t.ID = fmt.Sprintf("cli-npm-%d", seq)
		tools = append(tools, t)
	}

	// 2. Pure-Go pnpm global packages (~2ms instead of ~1s Node.js spawn)
	for _, t := range scanPnpmGlobalFast(homeDir) {
		seq++
		t.ID = fmt.Sprintf("cli-pnpm-%d", seq)
		tools = append(tools, t)
	}

	// 3. Pure-Go uv tools (~1ms instead of subprocess spawn)
	for _, t := range scanUvToolsFast(homeDir) {
		seq++
		t.ID = fmt.Sprintf("cli-uv-%d", seq)
		tools = append(tools, t)
	}

	// 4. ~/.local/bin standalone user tools
	localBin := filepath.Join(homeDir, ".local", "bin")
	if entries, err := os.ReadDir(localBin); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			fullPath := filepath.Join(localBin, name)
			var sz int64
			if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
				sz = info.Size()
			}
			seq++
			tools = append(tools, GlobalCLITool{
				ID:           fmt.Sprintf("cli-bin-%d", seq),
				Manager:      "local_bin",
				Name:         name,
				Path:         fullPath,
				SizeBytes:    sz,
				UninstallCmd: "trash " + fullPath,
			})
		}
	}

	// Measure package & linked dotdir sizes concurrently with bounded parallelism
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range tools {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			t := &tools[idx]
			if t.Manager != "local_bin" && t.Path != "" {
				t.SizeBytes, _, _, _ = quickMeasureDir(t.Path, 800)
			}
			base := t.Name
			if slash := strings.LastIndex(base, "/"); slash >= 0 {
				base = base[slash+1:]
			}
			for _, cand := range []string{
				filepath.Join(homeDir, "."+base),
				filepath.Join(homeDir, "."+strings.TrimSuffix(base, "-cli")),
			} {
				if info, err := os.Stat(cand); err == nil && info.IsDir() {
					sz, _, _, _ := quickMeasureDir(cand, 600)
					t.LinkedDotdir = cand
					t.LinkedBytes = sz
					break
				}
			}
		}(i)
	}
	wg.Wait()

	sort.Slice(tools, func(i, j int) bool {
		if tools[i].SizeBytes != tools[j].SizeBytes {
			return tools[i].SizeBytes > tools[j].SizeBytes
		}
		return strings.ToLower(tools[i].Name) < strings.ToLower(tools[j].Name)
	})

	return tools
}

func readPkgVersion(pkgDir string) string {
	raw, err := os.ReadFile(filepath.Join(pkgDir, "package.json"))
	if err != nil {
		return ""
	}
	var pj struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &pj) == nil {
		return pj.Version
	}
	return ""
}

func scanNpmGlobalFast(ctx context.Context, homeDir string) []GlobalCLITool {
	candidates := []string{
		"/opt/homebrew/lib/node_modules",
		"/usr/local/lib/node_modules",
		filepath.Join(homeDir, ".npm-global", "lib", "node_modules"),
	}
	if nvmMatches, err := filepath.Glob(filepath.Join(homeDir, ".nvm", "versions", "node", "*", "lib", "node_modules")); err == nil {
		candidates = append(candidates, nvmMatches...)
	}

	seen := make(map[string]bool)
	var out []GlobalCLITool

	scanRoot := func(rootDir string) {
		entries, err := os.ReadDir(rootDir)
		if err != nil {
			return
		}
		for _, ent := range entries {
			name := ent.Name()
			if strings.HasPrefix(name, ".") || name == "npm" || name == "corepack" {
				continue
			}
			if strings.HasPrefix(name, "@") {
				scopeDir := filepath.Join(rootDir, name)
				subEntries, err := os.ReadDir(scopeDir)
				if err != nil {
					continue
				}
				for _, sub := range subEntries {
					if strings.HasPrefix(sub.Name(), ".") {
						continue
					}
					fullName := name + "/" + sub.Name()
					if seen[fullName] {
						continue
					}
					pkgPath := filepath.Join(scopeDir, sub.Name())
					seen[fullName] = true
					out = append(out, GlobalCLITool{
						Manager:      "npm",
						Name:         fullName,
						Version:      readPkgVersion(pkgPath),
						Path:         pkgPath,
						UninstallCmd: "npm uninstall -g " + fullName,
					})
				}
				continue
			}
			if seen[name] {
				continue
			}
			pkgPath := filepath.Join(rootDir, name)
			seen[name] = true
			out = append(out, GlobalCLITool{
				Manager:      "npm",
				Name:         name,
				Version:      readPkgVersion(pkgPath),
				Path:         pkgPath,
				UninstallCmd: "npm uninstall -g " + name,
			})
		}
	}

	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			scanRoot(dir)
		}
	}
	_ = ctx
	return out
}

func scanPnpmGlobalFast(homeDir string) []GlobalCLITool {
	globalRoot := filepath.Join(homeDir, "Library", "pnpm", "global")
	entries, err := os.ReadDir(globalRoot)
	if err != nil {
		return nil
	}

	seen := make(map[string]bool)
	var out []GlobalCLITool
	for _, verDir := range entries {
		if !verDir.IsDir() {
			continue
		}
		baseDir := filepath.Join(globalRoot, verDir.Name())
		raw, err := os.ReadFile(filepath.Join(baseDir, "package.json"))
		if err != nil {
			continue
		}
		var pj struct {
			Dependencies map[string]string `json:"dependencies"`
		}
		if json.Unmarshal(raw, &pj) != nil {
			continue
		}
		for name, ver := range pj.Dependencies {
			if seen[name] {
				continue
			}
			seen[name] = true
			pkgPath := filepath.Join(baseDir, "node_modules", name)
			if v := readPkgVersion(pkgPath); v != "" {
				ver = v
			}
			out = append(out, GlobalCLITool{
				Manager:      "pnpm",
				Name:         name,
				Version:      strings.TrimPrefix(ver, "^"),
				Path:         pkgPath,
				UninstallCmd: "pnpm remove -g " + name,
			})
		}
	}
	return out
}

func scanUvToolsFast(homeDir string) []GlobalCLITool {
	toolsDir := filepath.Join(homeDir, ".local", "share", "uv", "tools")
	entries, err := os.ReadDir(toolsDir)
	if err != nil {
		return nil
	}
	var out []GlobalCLITool
	for _, ent := range entries {
		name := ent.Name()
		if !ent.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		p := filepath.Join(toolsDir, name)
		out = append(out, GlobalCLITool{
			Manager:      "uv",
			Name:         name,
			Path:         p,
			UninstallCmd: "uv tool uninstall " + name,
		})
	}
	return out
}

// UninstallGlobalCLI runs the native package-manager uninstaller for one user-confirmed CLI tool.
func UninstallGlobalCLI(ctx context.Context, tool GlobalCLITool) (string, error) {
	tctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	homeDir, _ := os.UserHomeDir()

	switch tool.Manager {
	case "npm":
		bin, ok := lookupCommandInExtendedPATH("npm", homeDir)
		if !ok {
			bin = "npm"
		}
		out, err := exec.CommandContext(tctx, bin, "uninstall", "-g", tool.Name).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	case "pnpm":
		bin, ok := lookupCommandInExtendedPATH("pnpm", homeDir)
		if !ok {
			bin = "pnpm"
		}
		out, err := exec.CommandContext(tctx, bin, "remove", "-g", tool.Name).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	case "uv":
		bin, ok := lookupCommandInExtendedPATH("uv", homeDir)
		if !ok {
			bin = "uv"
		}
		out, err := exec.CommandContext(tctx, bin, "tool", "uninstall", tool.Name).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	default:
		return "", fmt.Errorf("manager %s uses Trash path removal instead of CLI uninstall", tool.Manager)
	}
}
