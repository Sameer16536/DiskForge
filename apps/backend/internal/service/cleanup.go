package service

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Sameer16536/go-boilerplate/internal/validation"
	"github.com/rs/zerolog"
)

// SafetyLevel indicates how safe a cleanup suggestion is to auto-delete.
type SafetyLevel string

const (
	SafetyLevelSafe    SafetyLevel = "safe"
	SafetyLevelCaution SafetyLevel = "caution"
)

// JunkSuggestion represents a single temporary/cache folder or unnecessary file group
// recommended for cleanup, along with its size and safety classification.
type JunkSuggestion struct {
	ID          string      `json:"id"`
	Category    string      `json:"category"`
	Path        string      `json:"path"`
	Description string      `json:"description"`
	SizeBytes   int64       `json:"size_bytes"`
	SizeHuman   string      `json:"size_human"`
	FileCount   int64       `json:"file_count"`
	SafetyLevel SafetyLevel `json:"safety_level"`
	IsDirectory bool        `json:"is_directory"`
}

// JunkScanRequest configures a scan for temporary, cache, and unnecessary files.
type JunkScanRequest struct {
	ExtraPath string `json:"extra_path,omitempty"`
}

// Validate implements validation.Validatable.
func (r *JunkScanRequest) Validate() error {
	trimmed := strings.TrimSpace(r.ExtraPath)
	if trimmed == "" {
		return nil
	}
	if strings.ContainsRune(trimmed, '\x00') || strings.HasPrefix(trimmed, `\\`) {
		return validation.CustomValidationErrors{{
			Field:   "extra_path",
			Message: "invalid or UNC network path is not allowed",
		}}
	}
	return nil
}

// JunkScanReport summarizes all discovered junk/temp cleanup opportunities.
type JunkScanReport struct {
	ScannedAt       time.Time        `json:"scanned_at"`
	TotalBytes      int64            `json:"total_bytes"`
	TotalHuman      string           `json:"total_human"`
	SafeBytes       int64            `json:"safe_bytes"`
	SafeHuman       string           `json:"safe_human"`
	SuggestionCount int              `json:"suggestion_count"`
	Suggestions     []JunkSuggestion `json:"suggestions"`
}

// DeleteJunkRequest specifies either manual paths to delete or one-click AutoSafeOnly mode.
type DeleteJunkRequest struct {
	Paths        []string `json:"paths"`
	AutoSafeOnly bool     `json:"auto_safe_only"`
}

// Validate ensures either AutoSafeOnly is true or at least one path is provided.
func (r *DeleteJunkRequest) Validate() error {
	if !r.AutoSafeOnly && len(r.Paths) == 0 {
		return validation.CustomValidationErrors{{
			Field:   "paths",
			Message: "either auto_safe_only=true or at least one path is required",
		}}
	}
	return nil
}

// DeleteJunkResult records the outcome of cleaning one target path.
type DeleteJunkResult struct {
	Path        string `json:"path"`
	DeletedFiles int64 `json:"deleted_files"`
	SkippedFiles int64 `json:"skipped_files"`
	FreedBytes  int64  `json:"freed_bytes"`
	FreedHuman  string `json:"freed_human"`
	Error       string `json:"error,omitempty"`
}

// DeleteJunkReport summarizes total space reclaimed across a manual or auto cleanup run.
type DeleteJunkReport struct {
	CompletedAt    time.Time          `json:"completed_at"`
	AutoSafeOnly   bool               `json:"auto_safe_only"`
	TotalFreed     int64              `json:"total_freed_bytes"`
	TotalFreedHuman string            `json:"total_freed_human"`
	DeletedFiles   int64              `json:"deleted_files"`
	SkippedFiles   int64              `json:"skipped_files"`
	Results        []DeleteJunkResult `json:"results"`
}

// CleanupService discovers safe-to-remove temporary/cache files and executes either
// one-click safe auto-cleanup or manual selective deletion with safety guards.
type CleanupService struct {
	logger *zerolog.Logger
}

// NewCleanupService constructs a CleanupService bound to the maintenance logger.
func NewCleanupService(logger *zerolog.Logger) *CleanupService {
	if logger == nil {
		nop := zerolog.Nop()
		logger = &nop
	}
	return &CleanupService{logger: logger}
}

// ScanJunk inspects standard Windows temp/cache directories (and optional extraPath
// for stale .tmp/.bak/.old/.dmp files) and returns actionable cleanup suggestions.
func (c *CleanupService) ScanJunk(ctx context.Context, req JunkScanRequest) (*JunkScanReport, error) {
	candidates := c.defaultJunkCandidates()
	suggestions := make([]JunkSuggestion, 0, len(candidates))

	var totalBytes, safeBytes int64
	for _, cand := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if cand.path == "" {
			continue
		}
		size, files, err := measureDirContents(ctx, cand.path)
		if err != nil || size == 0 {
			continue
		}
		totalBytes += size
		if cand.safety == SafetyLevelSafe {
			safeBytes += size
		}
		suggestions = append(suggestions, JunkSuggestion{
			ID:          cand.id,
			Category:    cand.category,
			Path:        cand.path,
			Description: cand.description,
			SizeBytes:   size,
			SizeHuman:   FormatBytes(size),
			FileCount:   files,
			SafetyLevel: cand.safety,
			IsDirectory: true,
		})
	}

	if strings.TrimSpace(req.ExtraPath) != "" {
		stale, staleErr := c.scanStaleTempFiles(ctx, req.ExtraPath)
		if staleErr != nil {
			return nil, staleErr
		}
		for _, item := range stale {
			totalBytes += item.SizeBytes
			suggestions = append(suggestions, item)
		}
	}

	report := &JunkScanReport{
		ScannedAt:       time.Now().UTC(),
		TotalBytes:      totalBytes,
		TotalHuman:      FormatBytes(totalBytes),
		SafeBytes:       safeBytes,
		SafeHuman:       FormatBytes(safeBytes),
		SuggestionCount: len(suggestions),
		Suggestions:     suggestions,
	}

	c.logger.Info().
		Str("operation", "junk_scan").
		Int("suggestions", report.SuggestionCount).
		Str("total_human", report.TotalHuman).
		Str("safe_human", report.SafeHuman).
		Msg("junk cleanup scan completed")

	return report, nil
}

// DeleteJunk removes either all "safe" junk targets (when AutoSafeOnly is true) or
// the explicitly selected req.Paths. For directories, only their contents are cleared
// so the parent temp/cache folder itself remains intact. Locked files are skipped gracefully.
func (c *CleanupService) DeleteJunk(ctx context.Context, req DeleteJunkRequest) (*DeleteJunkReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	targets := req.Paths
	if req.AutoSafeOnly {
		scan, err := c.ScanJunk(ctx, JunkScanRequest{})
		if err != nil {
			return nil, err
		}
		targets = make([]string, 0, len(scan.Suggestions))
		for _, s := range scan.Suggestions {
			if s.SafetyLevel == SafetyLevelSafe {
				targets = append(targets, s.Path)
			}
		}
	}

	report := &DeleteJunkReport{
		CompletedAt:  time.Now().UTC(),
		AutoSafeOnly: req.AutoSafeOnly,
		Results:      make([]DeleteJunkResult, 0, len(targets)),
	}

	for _, rawPath := range targets {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		validatedPath, err := validateCleanTarget(rawPath)
		if err != nil {
			report.Results = append(report.Results, DeleteJunkResult{
				Path:  rawPath,
				Error: err.Error(),
			})
			continue
		}

		res := c.cleanPath(ctx, validatedPath)
		report.Results = append(report.Results, res)
		report.TotalFreed += res.FreedBytes
		report.DeletedFiles += res.DeletedFiles
		report.SkippedFiles += res.SkippedFiles
	}

	report.TotalFreedHuman = FormatBytes(report.TotalFreed)
	c.logger.Info().
		Str("operation", "junk_delete").
		Bool("auto_safe_only", req.AutoSafeOnly).
		Int64("deleted_files", report.DeletedFiles).
		Int64("skipped_files", report.SkippedFiles).
		Str("freed", report.TotalFreedHuman).
		Msg("junk cleanup completed")

	return report, nil
}

type junkCandidate struct {
	id          string
	category    string
	path        string
	description string
	safety      SafetyLevel
}

// defaultJunkCandidates returns standard Windows temporary, crash-dump, and cache locations.
func (c *CleanupService) defaultJunkCandidates() []junkCandidate {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	userTemp := os.TempDir()
	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}

	candidates := []junkCandidate{
		{
			id:          "user_temp",
			category:    "Windows User Temp",
			path:        userTemp,
			description: "Temporary files created by user applications (safe to clear; in-use files are skipped).",
			safety:      SafetyLevelSafe,
		},
		{
			id:          "windows_temp",
			category:    "Windows System Temp",
			path:        filepath.Join(systemRoot, "Temp"),
			description: "System-wide temporary installer and service files.",
			safety:      SafetyLevelSafe,
		},
		{
			id:          "win_update_cache",
			category:    "Windows Update Download Cache",
			path:        filepath.Join(systemRoot, "SoftwareDistribution", "Download"),
			description: "Downloaded Windows Update installers (clear only when updates are not installing).",
			safety:      SafetyLevelCaution,
		},
	}

	if localAppData != "" {
		candidates = append(candidates,
			junkCandidate{
				id:          "crash_dumps",
				category:    "Application Crash Dumps",
				path:        filepath.Join(localAppData, "CrashDumps"),
				description: "Memory dump files left behind after app crashes.",
				safety:      SafetyLevelSafe,
			},
			junkCandidate{
				id:          "go_build_cache",
				category:    "Go Build Cache",
				path:        filepath.Join(localAppData, "go-build"),
				description: "Compiled Go intermediate cache (rebuilt automatically on demand).",
				safety:      SafetyLevelSafe,
			},
			junkCandidate{
				id:          "npm_cache",
				category:    "NPM Package Cache",
				path:        filepath.Join(localAppData, "npm-cache"),
				description: "Cached npm tarballs from Node.js installations.",
				safety:      SafetyLevelSafe,
			},
		)
	}

	return candidates
}

// scanStaleTempFiles finds .tmp, .bak, .old, and .dmp files older than 7 days inside extraPath.
func (c *CleanupService) scanStaleTempFiles(ctx context.Context, extraPath string) ([]JunkSuggestion, error) {
	abs, err := filepath.Abs(extraPath)
	if err != nil {
		return nil, fmt.Errorf("resolve extra_path %q: %w", extraPath, err)
	}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	var out []JunkSuggestion

	walkErr := filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".tmp" && ext != ".bak" && ext != ".old" && ext != ".dmp" {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().After(cutoff) || info.Size() == 0 {
			return nil
		}
		out = append(out, JunkSuggestion{
			ID:          "stale_" + strconv.Itoa(len(out)) + "_" + filepath.Base(path),
			Category:    "Stale Temp/Backup File (>7d)",
			Path:        path,
			Description: fmt.Sprintf("Unused %s file last modified %s", ext, info.ModTime().Format("2006-01-02")),
			SizeBytes:   info.Size(),
			SizeHuman:   FormatBytes(info.Size()),
			FileCount:   1,
			SafetyLevel: SafetyLevelCaution,
			IsDirectory: false,
		})
		if len(out) >= 50 {
			return filepath.SkipAll
		}
		return nil
	})
	if walkErr != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, nil
}

// cleanPath deletes a single file or empties a directory's contents while leaving
// the directory itself intact. Symlinks/junctions are unlinked safely rather than traversed,
// and files locked by running processes are skipped gracefully.
func (c *CleanupService) cleanPath(ctx context.Context, absPath string) DeleteJunkResult {
	res := DeleteJunkResult{Path: absPath}
	info, err := os.Lstat(absPath)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		size := info.Size()
		if err := os.Remove(absPath); err != nil {
			res.SkippedFiles = 1
			res.Error = err.Error()
		} else {
			res.DeletedFiles = 1
			if info.Mode()&os.ModeSymlink == 0 {
				res.FreedBytes = size
			}
		}
		res.FreedHuman = FormatBytes(res.FreedBytes)
		return res
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			res.Error = ctx.Err().Error()
			break
		}
		child := filepath.Join(absPath, entry.Name())
		childInfo, lstatErr := os.Lstat(child)
		if lstatErr != nil {
			res.SkippedFiles++
			continue
		}
		if childInfo.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(child); err != nil {
				res.SkippedFiles++
			} else {
				res.DeletedFiles++
			}
			continue
		}
		childSize, childFiles, _ := measureEntry(ctx, child)
		if err := os.RemoveAll(child); err != nil {
			res.SkippedFiles += max64(1, childFiles)
		} else {
			res.DeletedFiles += max64(1, childFiles)
			res.FreedBytes += childSize
		}
	}
	res.FreedHuman = FormatBytes(res.FreedBytes)
	return res
}

func measureEntry(ctx context.Context, p string) (int64, int64, error) {
	info, err := os.Lstat(p)
	if err != nil {
		return 0, 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, 1, nil
	}
	if !info.IsDir() {
		return info.Size(), 1, nil
	}
	return measureDirContents(ctx, p)
}

func measureDirContents(ctx context.Context, dir string) (int64, int64, error) {
	var total, files int64
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
			files++
		}
		return nil
	})
	return total, files, err
}

func validateCleanTarget(rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || strings.ContainsRune(trimmed, '\x00') {
		return "", fmt.Errorf("invalid empty or malformed path")
	}
	if strings.HasPrefix(trimmed, `\\`) {
		return "", fmt.Errorf("UNC network paths are not permitted")
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid path %q: %w", rawPath, err)
	}
	if isProtectedSystemRoot(absPath) {
		return "", fmt.Errorf("refused to delete protected system path %q", rawPath)
	}
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		if isProtectedSystemRoot(resolved) {
			return "", fmt.Errorf("refused to delete symlink pointing to protected system path %q", rawPath)
		}
		return resolved, nil
	}
	return absPath, nil
}

// isProtectedSystemRoot prevents accidental deletion of drive roots or core OS folders.
func isProtectedSystemRoot(absPath string) bool {
	cleaned := strings.ToLower(filepath.Clean(absPath))
	if len(cleaned) <= 3 && strings.HasSuffix(cleaned, `:\`) {
		return true
	}
	if cleaned == "/" || cleaned == `\` {
		return true
	}

	systemRoot := strings.ToLower(strings.TrimSpace(os.Getenv("SystemRoot")))
	if systemRoot == "" {
		systemRoot = `c:\windows`
	}

	protectedPrefixes := []string{
		systemRoot,
		`c:\windows`,
		`c:\program files`,
		`c:\program files (x86)`,
		`c:\programdata`,
	}
	for _, p := range protectedPrefixes {
		if cleaned == p || strings.HasPrefix(cleaned, p+`\`) {
			// Allow explicitly targeting Windows Temp or SoftwareDistribution\Download
			if cleaned == filepath.Join(systemRoot, "temp") ||
				cleaned == `c:\windows\temp` ||
				cleaned == filepath.Join(systemRoot, "softwaredistribution", "download") ||
				cleaned == `c:\windows\softwaredistribution\download` {
				return false
			}
			return true
		}
	}
	if cleaned == `c:\users` {
		return true
	}
	return false
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
