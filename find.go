package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func findLogRoot(explicit string) (string, error) {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(abs); err != nil {
			return "", err
		}
		if root := pickBestRoot(abs); root != "" {
			return root, nil
		}
		return abs, nil
	}

	candidates := make([]string, 0, 8)
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
		candidates = append(candidates, parentDirs(cwd, 3)...)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates, exeDir)
		candidates = append(candidates, parentDirs(exeDir, 3)...)
	}

	seen := map[string]bool{}
	for _, dir := range candidates {
		dir = filepath.Clean(dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if root := pickBestRoot(dir); root != "" {
			return root, nil
		}
	}
	return "", os.ErrNotExist
}

func parentDirs(start string, n int) []string {
	out := make([]string, 0, n)
	cur := start
	for i := 0; i < n; i++ {
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		out = append(out, parent)
		cur = parent
	}
	return out
}

func pickBestRoot(dir string) string {
	if merged := newestMerged(dir); merged != "" {
		return merged
	}
	if hasBatteryLogs(filepath.Join(dir, "logs")) {
		return dir
	}
	if hasBatteryLogs(dir) {
		return dir
	}
	return ""
}

func newestMerged(dir string) string {
	merged := filepath.Join(dir, "_merged")
	entries, err := os.ReadDir(merged)
	if err != nil {
		return ""
	}
	type item struct {
		path string
		mod  time.Time
	}
	found := make([]item, 0)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(merged, e.Name())
		if hasBatteryLogs(p) || hasBatteryLogs(filepath.Join(p, "logs")) {
			info, err := e.Info()
			mod := time.Time{}
			if err == nil {
				mod = info.ModTime()
			}
			found = append(found, item{path: p, mod: mod})
		}
	}
	if len(found) == 0 {
		return ""
	}
	sort.Slice(found, func(i, j int) bool { return found[i].mod.After(found[j].mod) })
	return found[0].path
}

func hasBatteryLogs(root string) bool {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return false
	}
	return len(collectBatteryFiles(root)) > 0
}

func collectBatteryFiles(root string) []string {
	searchRoot := root
	if logs := filepath.Join(root, "logs"); dirExists(logs) {
		searchRoot = logs
	}

	var files []string
	_ = filepath.WalkDir(searchRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "_analysis" || name == "_packages" || name == "_merged" || name == "maps" || name == "binary" || name == "snapshots" || name == "dlog" {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if strings.HasSuffix(base, ".rrzipped") || strings.HasSuffix(base, ".nav") {
			return nil
		}
		if isBatterySource(base) {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isBatterySource(base string) bool {
	switch {
	case strings.HasPrefix(base, "rrldr_server"):
		return true
	case strings.HasPrefix(base, "rriot_normal"):
		return true
	case strings.Contains(base, "eventtask") && strings.Contains(base, "normal"):
		return true
	default:
		return false
	}
}

func collectWorkflowFiles(root string) []string {
	searchRoot := root
	if logs := filepath.Join(root, "logs"); dirExists(logs) {
		searchRoot = logs
	}

	var files []string
	_ = filepath.WalkDir(searchRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "_analysis" || name == "_packages" || name == "_merged" || name == "maps" || name == "binary" || name == "snapshots" || name == "dlog" {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if strings.HasSuffix(base, ".rrzipped") || strings.HasSuffix(base, ".nav") {
			return nil
		}
		if isWorkflowSource(base) {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func isWorkflowSource(base string) bool {
	switch {
	case strings.HasPrefix(base, "app_proxy"):
		return true
	case strings.HasPrefix(base, "rrldr_server"):
		return true
	case strings.HasPrefix(base, "nav_normal"):
		return true
	default:
		return false
	}
}

func collectStationFiles(root string) []string {
	searchRoot := root
	if logs := filepath.Join(root, "logs"); dirExists(logs) {
		searchRoot = logs
	}

	var files []string
	_ = filepath.WalkDir(searchRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "_analysis" || name == "_packages" || name == "_merged" || name == "maps" || name == "binary" || name == "snapshots" || name == "dlog" {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if strings.HasSuffix(base, ".rrzipped") || strings.HasSuffix(base, ".nav") {
			return nil
		}
		if strings.HasPrefix(base, "rrldr_server") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func collectWlanFiles(root string) []string {
	searchRoot := root
	if logs := filepath.Join(root, "logs"); dirExists(logs) {
		searchRoot = logs
	}

	var files []string
	_ = filepath.WalkDir(searchRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "_analysis" || name == "_packages" || name == "_merged" || name == "maps" || name == "binary" || name == "snapshots" || name == "dlog" {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if strings.HasSuffix(base, ".rrzipped") || strings.HasSuffix(base, ".nav") {
			return nil
		}
		if isWlanSource(base) {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func isWlanSource(base string) bool {
	switch {
	case strings.HasPrefix(base, "wifi_manager"):
		return true
	case strings.HasPrefix(base, "rriot_normal"):
		return true
	case strings.HasPrefix(base, "app_proxy"):
		return true
	case base == "messages.log" || strings.HasPrefix(base, "messages."):
		return true
	default:
		return false
	}
}

func collectCleanFiles(root string) []string {
	searchRoot := root
	if logs := filepath.Join(root, "logs"); dirExists(logs) {
		searchRoot = logs
	}

	var files []string
	_ = filepath.WalkDir(searchRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "_analysis" || name == "_packages" || name == "_merged" || name == "maps" || name == "binary" || name == "snapshots" || name == "dlog" {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if strings.HasSuffix(base, ".rrzipped") || strings.HasSuffix(base, ".nav") {
			return nil
		}
		if isCleanSource(base) {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func isCleanSource(base string) bool {
	switch {
	case strings.HasPrefix(base, "app_proxy"):
		return true
	case strings.HasPrefix(base, "app_persist"):
		return true
	case strings.Contains(base, "eventtask") && strings.Contains(base, "persist"):
		return true
	case strings.HasPrefix(base, "nav_normal"):
		return true
	case strings.HasPrefix(base, "rrldr_server"):
		return true
	case base == "flag_cleanbegin.log" || base == "flag_cleanend.log":
		return true
	default:
		return false
	}
}
