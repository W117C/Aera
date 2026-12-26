// Modified 2026 by W117C for Aera (https://github.com/W117C/Aera):
// Extracted upstream Mole cmd/analyze into reusable package analyzecore (GPL-3.0).

//go:build darwin

package analyzecore

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ScanProgress carries real-time scan counters emitted during directory or overview scans.
type ScanProgress struct {
	Path         string `json:"path"`
	FilesScanned int64  `json:"files_scanned"`
	DirsScanned  int64  `json:"dirs_scanned"`
	BytesScanned int64  `json:"bytes_scanned"`
	CurrentPath  string `json:"current_path"`
	Phase        string `json:"phase"`
	Completed    int    `json:"completed,omitempty"`
	Total        int    `json:"total,omitempty"`
}

// Entry represents a measured directory or file in Disk Lens.
type Entry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	IsDir      bool   `json:"is_dir"`
	ScanStatus string `json:"scan_status"`
	Cleanable  bool   `json:"cleanable"`
	Insight    bool   `json:"insight"`
	LastAccess string `json:"last_access,omitempty"`
}

// FileEntry represents a top large file discovered during a directory scan.
type FileEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// ScanOutput is the complete scan response for overview or directory mode.
type ScanOutput struct {
	Path       string      `json:"path"`
	ScanStatus string      `json:"scan_status"`
	Overview   bool        `json:"overview"`
	Entries    []Entry     `json:"entries"`
	LargeFiles []FileEntry `json:"large_files,omitempty"`
	TotalSize  int64       `json:"total_size"`
	TotalFiles int64       `json:"total_files"`
	DurationMs int64       `json:"duration_ms"`
}

// TrashResult summarizes an audited batch Trash operation.
type TrashResult struct {
	RemovedPaths []string          `json:"removed_paths"`
	Failed       map[string]string `json:"failed,omitempty"`
	TotalCount   int64             `json:"total_count"`
	LogWarning   string            `json:"log_warning,omitempty"`
}

// ScanOverview measures Mole's machine-wide overview roots (Home, User Library,
// Applications, System Library, Insights, and mounted writable volumes) concurrently,
// emitting progress as each root finishes.
func ScanOverview(ctx context.Context, onProgress func(ScanProgress)) (ScanOutput, error) {
	start := time.Now()
	insightEntries := createInsightEntries()
	overviewEntries := createOverviewEntriesWithInsights(insightEntries)
	insightPaths := make(map[string]bool, len(insightEntries))
	for _, insight := range insightEntries {
		insightPaths[insight.Path] = true
	}

	measured := make([]dirEntry, len(overviewEntries))
	sem := make(chan struct{}, maxConcurrentOverview)
	var completed atomic.Int32
	var bytesAcc atomic.Int64
	totalRoots := len(overviewEntries)

	var wg sync.WaitGroup
	for idx, item := range overviewEntries {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				item.State = scanUnavailable
				measured[idx] = item
				return
			}

			var (
				size int64
				err  error
			)
			if cached, state, cacheErr := loadOverviewCachedMeasurement(item.Path); cacheErr == nil && cached > 0 {
				size, item.State = cached, state
			} else {
				measureCtx, cancel := context.WithTimeout(ctx, duTimeout)
				defer cancel()
				if insightPaths[item.Path] {
					size, err = measureInsightSize(measureCtx, item.Path)
				} else {
					size, err = measureOverviewSize(measureCtx, item.Path)
				}
				item.State = measurementState(size, err)
			}
			item.Size = size
			measured[idx] = item

			doneCount := int(completed.Add(1))
			if size > 0 {
				bytesAcc.Add(size)
			}
			if onProgress != nil {
				onProgress(ScanProgress{
					Path:         "/",
					BytesScanned: bytesAcc.Load(),
					CurrentPath:  item.Path,
					Phase:        "overview",
					Completed:    doneCount,
					Total:        totalRoots,
				})
			}
		})
	}
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return ScanOutput{}, err
	}

	filtered := make([]dirEntry, 0, len(measured))
	for _, entry := range measured {
		if entry.Size == 0 && entry.State == scanComplete {
			continue
		}
		filtered = append(filtered, entry)
	}
	sortDirEntriesBySize(filtered)

	return ScanOutput{
		Path:       "/",
		ScanStatus: entryScanState(filtered).String(),
		Overview:   true,
		Entries:    exportEntries(filtered, true, insightPaths),
		TotalSize:  overviewTotalSize(filtered),
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

// ScanDirectory performs a concurrent, APFS-clone-aware directory scan with
// periodic live progress callbacks and cancellation support via ctx.
func ScanDirectory(ctx context.Context, targetPath string, onProgress func(ScanProgress)) (ScanOutput, error) {
	start := time.Now()
	cleaned := filepath.Clean(targetPath)
	if cleaned == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			cleaned = home
		}
	} else if strings.HasPrefix(cleaned, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			cleaned = filepath.Join(home, cleaned[2:])
		}
	}

	var filesScanned, dirsScanned, bytesScanned int64
	currentPath := &atomic.Value{}
	currentPath.Store(cleaned)

	doneCh := make(chan struct{})
	if onProgress != nil {
		go func() {
			ticker := time.NewTicker(120 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-doneCh:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					cur, _ := currentPath.Load().(string)
					onProgress(ScanProgress{
						Path:         cleaned,
						FilesScanned: atomic.LoadInt64(&filesScanned),
						DirsScanned:  atomic.LoadInt64(&dirsScanned),
						BytesScanned: atomic.LoadInt64(&bytesScanned),
						CurrentPath:  cur,
						Phase:        "directory",
					})
				}
			}
		}()
	}

	result, err := scanPathConcurrentAllEntries(ctx, cleaned, &filesScanned, &dirsScanned, &bytesScanned, currentPath)
	close(doneCh)
	if err != nil {
		return ScanOutput{}, err
	}

	largeFiles := make([]FileEntry, 0, len(result.LargeFiles))
	for _, f := range result.LargeFiles {
		largeFiles = append(largeFiles, FileEntry{
			Name: f.Name,
			Path: f.Path,
			Size: f.Size,
		})
	}

	return ScanOutput{
		Path:       cleaned,
		ScanStatus: result.State.String(),
		Overview:   false,
		Entries:    exportEntries(result.Entries, false, nil),
		LargeFiles: largeFiles,
		TotalSize:  result.TotalSize,
		TotalFiles: result.TotalFiles,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

// TrashPaths safely moves paths to the macOS Trash through Mole's headless
// validation and operations.log audit ledger.
func TrashPaths(paths []string, sizes map[string]int64) TrashResult {
	res := TrashResult{
		RemovedPaths: make([]string, 0, len(paths)),
		Failed:       make(map[string]string),
	}
	if len(paths) == 0 {
		return res
	}

	audit := newDeleteAudit(sizes)
	audit.begin()

	ordered := append([]string(nil), paths...)
	sort.Slice(ordered, func(i, j int) bool {
		return strings.Count(ordered[i], string(filepath.Separator)) > strings.Count(ordered[j], string(filepath.Separator))
	})

	var counter int64
	for _, p := range ordered {
		count, err := trashPathWithProgress(p, &counter)
		audit.record(p, err)
		res.TotalCount += count
		if err != nil {
			if os.IsNotExist(err) {
				res.RemovedPaths = append(res.RemovedPaths, p)
				continue
			}
			res.Failed[p] = err.Error()
			continue
		}
		res.RemovedPaths = append(res.RemovedPaths, p)
	}

	audit.end()
	res.LogWarning = audit.warning()
	if len(res.Failed) == 0 {
		res.Failed = nil
	}
	return res
}

// ListMountedVolumes returns mounted local writable external volumes under /Volumes.
func ListMountedVolumes() []Entry {
	vols := mountedVolumeOverviewEntries()
	return exportEntries(vols, false, nil)
}

func exportEntries(entries []dirEntry, isOverview bool, insightPaths map[string]bool) []Entry {
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		item := Entry{
			Name:       e.Name,
			Path:       e.Path,
			Size:       e.Size,
			IsDir:      e.IsDir,
			ScanStatus: e.State.String(),
			Cleanable:  e.IsDir && isCleanableDir(e.Path),
		}
		if isOverview && insightPaths != nil {
			item.Insight = insightPaths[e.Path]
		}
		if !e.LastAccess.IsZero() {
			item.LastAccess = e.LastAccess.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out
}
