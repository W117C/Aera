package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type keepListFile struct {
	Entries []AuditKeepEntry `json:"entries"`
}

func keepListPath(homeDir string) string {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	return filepath.Join(homeDir, ".config", "aera", "audit_keep.json")
}

// LoadKeepList reads the user's "still in use / ignore" entities from ~/.config/aera/audit_keep.json.
func LoadKeepList(homeDir string) []AuditKeepEntry {
	raw, err := os.ReadFile(keepListPath(homeDir))
	if err != nil {
		return nil
	}
	var doc keepListFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	out := make([]AuditKeepEntry, 0, len(doc.Entries))
	seen := make(map[string]bool)
	for _, e := range doc.Entries {
		k := strings.ToLower(strings.TrimSpace(e.Key))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		e.Key = k
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].DisplayName) < strings.ToLower(out[j].DisplayName)
	})
	return out
}

// AddKeepEntry persists a user-marked "still in use" entity so future deep audits stop flagging it.
func AddKeepEntry(homeDir, key, displayName string) ([]AuditKeepEntry, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return LoadKeepList(homeDir), nil
	}
	if strings.TrimSpace(displayName) == "" {
		displayName = key
	}

	entries := LoadKeepList(homeDir)
	updated := false
	for i := range entries {
		if entries[i].Key == k {
			entries[i].DisplayName = displayName
			entries[i].AddedAt = time.Now().Format("2006-01-02")
			updated = true
			break
		}
	}
	if !updated {
		entries = append(entries, AuditKeepEntry{
			Key:         k,
			DisplayName: displayName,
			AddedAt:     time.Now().Format("2006-01-02"),
		})
	}
	if err := saveKeepList(homeDir, entries); err != nil {
		return nil, err
	}
	return LoadKeepList(homeDir), nil
}

// RemoveKeepEntry restores a previously ignored entity so it will be audited again.
func RemoveKeepEntry(homeDir, key string) ([]AuditKeepEntry, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	entries := LoadKeepList(homeDir)
	kept := make([]AuditKeepEntry, 0, len(entries))
	for _, e := range entries {
		if e.Key != k {
			kept = append(kept, e)
		}
	}
	if err := saveKeepList(homeDir, kept); err != nil {
		return nil, err
	}
	return LoadKeepList(homeDir), nil
}

func saveKeepList(homeDir string, entries []AuditKeepEntry) error {
	p := keepListPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(keepListFile{Entries: entries}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
