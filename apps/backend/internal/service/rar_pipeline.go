package service

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Sameer16536/diskforge/internal/validation"
	"github.com/rs/zerolog"
)

var multiVolumePartRegex = regexp.MustCompile(`(?i)^(.*?)\.part(\d+)\.rar$`)

var allowedExtractors = map[string]string{
	"unrar.exe": "unrar",
	"unrar":     "unrar",
	"7z.exe":    "7z",
	"7z":        "7z",
}

// RarPipelineService orchestrates low-storage sequential .rar extraction:
// for each archive (or multi-volume set), it optionally scans for viruses, extracts
// into an isolated staging directory, verifies extraction, immediately deletes the .rar
// source(s) to reclaim disk space, and optionally streams extracted files into one combined file.
type RarPipelineService struct {
	logger  *zerolog.Logger
	scanner *VirusScannerService
}

// NewRarPipelineService creates a RarPipelineService backed by the given maintenance logger
// and VirusScannerService.
func NewRarPipelineService(logger *zerolog.Logger, scanner *VirusScannerService) *RarPipelineService {
	if logger == nil {
		nop := zerolog.Nop()
		logger = &nop
	}
	return &RarPipelineService{
		logger:  logger,
		scanner: scanner,
	}
}

// DiscoverRarRequest configures archive discovery from a directory and/or explicit file list.
type DiscoverRarRequest struct {
	SourceDir   string   `json:"source_dir,omitempty"`
	SourceFiles []string `json:"source_files,omitempty"`
}

// Validate checks that at least one of SourceDir or SourceFiles is provided.
func (r *DiscoverRarRequest) Validate() error {
	hasDir := strings.TrimSpace(r.SourceDir) != ""
	hasFiles := len(r.SourceFiles) > 0
	if !hasDir && !hasFiles {
		return validation.CustomValidationErrors{{
			Field:   "source_dir",
			Message: "either source_dir or source_files is required",
		}}
	}
	if hasDir && (strings.ContainsRune(r.SourceDir, '\x00') || strings.HasPrefix(strings.TrimSpace(r.SourceDir), `\\`)) {
		return validation.CustomValidationErrors{{
			Field:   "source_dir",
			Message: "source_dir must be a valid local path",
		}}
	}
	for _, f := range r.SourceFiles {
		if strings.ContainsRune(f, '\x00') || strings.HasPrefix(strings.TrimSpace(f), `\\`) {
			return validation.CustomValidationErrors{{
				Field:   "source_files",
				Message: "source_files must contain valid local paths",
			}}
		}
	}
	return nil
}

// DiscoverRarReport returns all discovered standalone and multi-volume RAR groups.
type DiscoverRarReport struct {
	SourceDir   string     `json:"source_dir,omitempty"`
	TotalGroups int        `json:"total_groups"`
	TotalBytes  int64      `json:"total_bytes"`
	TotalHuman  string     `json:"total_human"`
	Groups      []RarGroup `json:"groups"`
}

// ExtractRequest configures a sequential extract-verify-delete-combine pipeline run.
type ExtractRequest struct {
	SourceDir           string   `json:"source_dir,omitempty"`
	SourceFiles         []string `json:"source_files,omitempty"`
	OutputDir           string   `json:"output_dir"`
	CombineFilePath     string   `json:"combine_file_path,omitempty"`
	DeleteAfterExtract  bool     `json:"delete_after_extract"`
	RollingVolumeDelete bool     `json:"rolling_volume_delete,omitempty"`
	ScanBeforeExtract   bool     `json:"scan_before_extract"`
	DryRun              bool     `json:"dry_run"`
	UnrarPath           string   `json:"unrar_path,omitempty"`
	ScannerPath         string   `json:"scanner_path,omitempty"`
	Password            string   `json:"password,omitempty"`
	TrustedHashes       []string `json:"trusted_hashes,omitempty"`
}

// Validate checks required directories/files and ensures OutputDir is distinct from SourceDir
// when CombineFilePath is used. Implements validation.Validatable.
func (r *ExtractRequest) Validate() error {
	var errs validation.CustomValidationErrors

	hasDir := strings.TrimSpace(r.SourceDir) != ""
	hasFiles := len(r.SourceFiles) > 0
	if !hasDir && !hasFiles {
		errs = append(errs, validation.CustomValidationError{
			Field:   "source_dir",
			Message: "either source_dir or source_files is required",
		})
	}
	if strings.TrimSpace(r.OutputDir) == "" {
		errs = append(errs, validation.CustomValidationError{
			Field:   "output_dir",
			Message: "output_dir is required",
		})
	}

	if hasDir && (strings.ContainsRune(r.SourceDir, '\x00') || strings.HasPrefix(strings.TrimSpace(r.SourceDir), `\\`)) {
		errs = append(errs, validation.CustomValidationError{
			Field:   "source_dir",
			Message: "source_dir must be a valid local path",
		})
	}
	if strings.ContainsRune(r.OutputDir, '\x00') || strings.HasPrefix(strings.TrimSpace(r.OutputDir), `\\`) {
		errs = append(errs, validation.CustomValidationError{
			Field:   "output_dir",
			Message: "output_dir must be a valid local path",
		})
	}
	for _, f := range r.SourceFiles {
		if strings.ContainsRune(f, '\x00') || strings.HasPrefix(strings.TrimSpace(f), `\\`) {
			errs = append(errs, validation.CustomValidationError{
				Field:   "source_files",
				Message: "source_files must contain valid local paths",
			})
			break
		}
	}

	if strings.TrimSpace(r.CombineFilePath) != "" {
		if strings.ContainsRune(r.CombineFilePath, '\x00') || strings.HasPrefix(strings.TrimSpace(r.CombineFilePath), `\\`) {
			errs = append(errs, validation.CustomValidationError{
				Field:   "combine_file_path",
				Message: "combine_file_path must be a valid local path",
			})
		} else {
			outAbs, errOut := filepath.Abs(r.OutputDir)
			combAbs, errComb := filepath.Abs(r.CombineFilePath)
			if errOut == nil && errComb == nil && strings.EqualFold(filepath.Clean(outAbs), filepath.Clean(combAbs)) {
				errs = append(errs, validation.CustomValidationError{
					Field:   "combine_file_path",
					Message: "combine_file_path must be a file path, not output_dir itself",
				})
			}
			if hasDir {
				srcAbs, errSrc := filepath.Abs(r.SourceDir)
				if errSrc == nil && errOut == nil && strings.EqualFold(filepath.Clean(srcAbs), filepath.Clean(outAbs)) {
					errs = append(errs, validation.CustomValidationError{
						Field:   "output_dir",
						Message: "output_dir must be distinct from source_dir when combine_file_path is set",
					})
				}
			}
		}
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// RarGroup represents either a single standalone .rar file or a multi-volume .partN.rar set
// that must be extracted together before its source volumes can be safely deleted.
type RarGroup struct {
	GroupName    string   `json:"group_name"`
	EntryArchive string   `json:"entry_archive"`
	AllVolumes   []string `json:"all_volumes"`
	TotalBytes   int64    `json:"total_bytes"`
	TotalHuman   string   `json:"total_human"`
	IsMultiPart  bool     `json:"is_multi_part"`
	Warning      string   `json:"warning,omitempty"`
}

// GroupExtractResult records the outcome of processing one RarGroup.
type GroupExtractResult struct {
	GroupName           string     `json:"group_name"`
	EntryArchive        string     `json:"entry_archive"`
	Volumes             []string   `json:"volumes"`
	ArchiveBytes        int64      `json:"archive_bytes"`
	ScanStatus          ScanStatus `json:"scan_status,omitempty"`
	ScanSHA256          string     `json:"scan_sha256,omitempty"`
	Extracted           bool       `json:"extracted"`
	ExtractedFilesCount int        `json:"extracted_files_count"`
	Deleted             bool       `json:"deleted"`
	FreedBytes          int64      `json:"freed_bytes"`
	FreeSpaceAfter      int64      `json:"free_space_after_bytes,omitempty"`
	SkippedReason       string     `json:"skipped_reason,omitempty"`
	Error               string     `json:"error,omitempty"`
	DurationMs          int64      `json:"duration_ms"`
}

// ExtractReport summarizes the entire sequential .rar extraction and optional combine run.
type ExtractReport struct {
	SourceDir        string               `json:"source_dir,omitempty"`
	SourceFiles      []string             `json:"source_files,omitempty"`
	OutputDir        string               `json:"output_dir"`
	CombineFilePath  string               `json:"combine_file_path,omitempty"`
	CombineFileBytes int64                `json:"combine_file_bytes,omitempty"`
	CombinedPieces   int                  `json:"combined_pieces,omitempty"`
	DryRun           bool                 `json:"dry_run"`
	ExtractorTool    string               `json:"extractor_tool"`
	StartedAt        time.Time            `json:"started_at"`
	DurationMs       int64                `json:"duration_ms"`
	TotalGroups      int                  `json:"total_groups"`
	ExtractedGroups  int                  `json:"extracted_groups"`
	DeletedGroups    int                  `json:"deleted_groups"`
	SkippedGroups    int                  `json:"skipped_groups"`
	TotalFreedBytes  int64                `json:"total_freed_bytes"`
	TotalFreedHuman  string               `json:"total_freed_human"`
	Results          []GroupExtractResult `json:"results"`
}

// DetectExtractor locates WinRAR's UnRAR.exe, 7-Zip's 7z.exe, or CLI equivalents in PATH
// and returns the executable path and tool kind ("unrar" or "7z").
func DetectExtractor(customPath string) (string, string, error) {
	if strings.TrimSpace(customPath) != "" {
		return validateToolBinary(customPath, allowedExtractors)
	}

	candidates := []struct {
		path string
		kind string
	}{
		{`C:\Program Files\WinRAR\UnRAR.exe`, "unrar"},
		{`C:\Program Files (x86)\WinRAR\UnRAR.exe`, "unrar"},
		{`C:\Program Files\7-Zip\7z.exe`, "7z"},
		{`C:\Program Files (x86)\7-Zip\7z.exe`, "7z"},
	}
	for _, c := range candidates {
		if _, err := os.Stat(c.path); err == nil {
			return c.path, c.kind, nil
		}
	}
	for _, name := range []string{"unrar", "UnRAR.exe", "7z", "7z.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			kind := "unrar"
			if strings.Contains(strings.ToLower(name), "7z") {
				kind = "7z"
			}
			return p, kind, nil
		}
	}

	return "", "", fmt.Errorf("no RAR extractor found (checked WinRAR UnRAR.exe and 7-Zip 7z.exe)")
}

// Discover discovers .rar archive groups from SourceFiles and/or SourceDir without extracting.
func (p *RarPipelineService) Discover(_ context.Context, req DiscoverRarRequest) (*DiscoverRarReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	groups, resolvedSource, err := resolveArchiveGroups(req.SourceDir, req.SourceFiles)
	if err != nil {
		return nil, err
	}

	var totalBytes int64
	for _, g := range groups {
		totalBytes += g.TotalBytes
	}

	return &DiscoverRarReport{
		SourceDir:   resolvedSource,
		TotalGroups: len(groups),
		TotalBytes:  totalBytes,
		TotalHuman:  FormatBytes(totalBytes),
		Groups:      groups,
	}, nil
}

// Run discovers .rar archives from req.SourceFiles and/or req.SourceDir, groups multi-volume
// sets, and for each group sequentially:
// 1) scans for viruses (if req.ScanBeforeExtract),
// 2) extracts into an isolated staging directory inside req.OutputDir,
// 3) verifies extraction and checks for Zip-Slip path traversal,
// 4) deletes the .rar source volume(s) (if req.DeleteAfterExtract && !req.DryRun),
// 5) syncs extracted files either into req.CombineFilePath (streaming with 1 MiB buffer)
//    or cleanly into req.OutputDir without clobbering unrelated files.
func (p *RarPipelineService) Run(ctx context.Context, req ExtractRequest) (*ExtractReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	absOutput, err := filepath.Abs(req.OutputDir)
	if err != nil {
		return nil, fmt.Errorf("resolve output_dir %q: %w", req.OutputDir, err)
	}

	groups, absSource, err := resolveArchiveGroups(req.SourceDir, req.SourceFiles)
	if err != nil {
		return nil, err
	}

	if !req.DryRun {
		if err := os.MkdirAll(absOutput, 0o755); err != nil {
			return nil, fmt.Errorf("create output_dir %q: %w", absOutput, err)
		}
	}

	extractorPath, extractorKind, err := DetectExtractor(req.UnrarPath)
	if err != nil {
		return nil, err
	}

	var scannerPath, scannerEngine string
	if req.ScanBeforeExtract && p.scanner != nil {
		scannerPath, scannerEngine, err = DetectScanner(req.ScannerPath)
		if err != nil {
			return nil, err
		}
	}

	start := time.Now()
	p.logger.Info().
		Str("operation", "rar_pipeline").
		Str("source_dir", absSource).
		Int("source_files_count", len(req.SourceFiles)).
		Str("output_dir", absOutput).
		Str("extractor", extractorPath).
		Int("groups", len(groups)).
		Bool("delete_after_extract", req.DeleteAfterExtract).
		Bool("scan_before_extract", req.ScanBeforeExtract).
		Bool("dry_run", req.DryRun).
		Msg("starting sequential RAR extraction pipeline")

	report := &ExtractReport{
		SourceDir:       absSource,
		SourceFiles:     req.SourceFiles,
		OutputDir:       absOutput,
		CombineFilePath: req.CombineFilePath,
		DryRun:          req.DryRun,
		ExtractorTool:   extractorPath,
		StartedAt:       time.Now().UTC(),
		TotalGroups:     len(groups),
		Results:         make([]GroupExtractResult, 0, len(groups)),
	}

	var combineSink *combineWriter
	if !req.DryRun && strings.TrimSpace(req.CombineFilePath) != "" && len(groups) > 0 {
		combineSink, err = newCombineWriter(req.CombineFilePath)
		if err != nil {
			return nil, err
		}
		defer func() {
			if combineSink != nil {
				combineSink.abort()
			}
		}()
	}

	runStamp := time.Now().UnixNano()
	for idx, g := range groups {
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		stageDir := filepath.Join(absOutput, fmt.Sprintf(".diskforge-stage-%d-%d", runStamp, idx))
		res := p.processGroup(ctx, g, absOutput, stageDir, extractorPath, extractorKind, scannerPath, scannerEngine, req, combineSink)
		report.Results = append(report.Results, res)

		if res.Extracted {
			report.ExtractedGroups++
		}
		if res.Deleted {
			report.DeletedGroups++
			report.TotalFreedBytes += res.FreedBytes
		} else if res.FreedBytes > 0 {
			report.TotalFreedBytes += res.FreedBytes
		}
		if res.SkippedReason != "" {
			report.SkippedGroups++
		}
	}

	if combineSink != nil {
		if report.ExtractedGroups > 0 {
			written, pieces, commitErr := combineSink.commit()
			combineSink = nil
			if commitErr != nil {
				p.logger.Error().Err(commitErr).Str("combine_file", req.CombineFilePath).Msg("failed to finalize combined output file")
				return report, commitErr
			}
			report.CombineFileBytes = written
			report.CombinedPieces = pieces
			p.logger.Info().
				Str("operation", "rar_combine").
				Str("combine_file", report.CombineFilePath).
				Int("pieces", pieces).
				Int64("total_bytes", written).
				Str("total_human", FormatBytes(written)).
				Msg("combined extracted files into single output")
		} else {
			combineSink.abort()
			combineSink = nil
		}
	}

	report.DurationMs = time.Since(start).Milliseconds()
	report.TotalFreedHuman = FormatBytes(report.TotalFreedBytes)

	p.logger.Info().
		Str("operation", "rar_pipeline").
		Int("total_groups", report.TotalGroups).
		Int("extracted", report.ExtractedGroups).
		Int("deleted", report.DeletedGroups).
		Int("skipped", report.SkippedGroups).
		Str("freed", report.TotalFreedHuman).
		Int64("duration_ms", report.DurationMs).
		Msg("sequential RAR extraction pipeline completed")

	return report, nil
}

// processGroup handles virus scanning, Zip-Slip pre-check, isolated staging extraction,
// verification, source deletion, and output/combine syncing for a single RarGroup.
func (p *RarPipelineService) processGroup(
	ctx context.Context,
	g RarGroup,
	absOutput string,
	stageDir string,
	extractorPath string,
	extractorKind string,
	scannerPath string,
	scannerEngine string,
	req ExtractRequest,
	combineSink *combineWriter,
) GroupExtractResult {
	start := time.Now()
	res := GroupExtractResult{
		GroupName:    g.GroupName,
		EntryArchive: g.EntryArchive,
		Volumes:      g.AllVolumes,
		ArchiveBytes: g.TotalBytes,
	}

	// Step 1: Optional virus scan on all volumes in the group before extracting.
	if req.ScanBeforeExtract && p.scanner != nil {
		for _, vol := range g.AllVolumes {
			absVol, absErr := filepath.Abs(vol)
			if absErr != nil {
				res.ScanStatus = ScanStatusError
				res.Error = fmt.Sprintf("resolve volume %s: %v", vol, absErr)
				res.SkippedReason = "virus_scan_error"
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
			scanRes := p.scanner.scanWithEngine(ctx, absVol, scannerPath, scannerEngine, true)
			res.ScanStatus = scanRes.Status
			res.ScanSHA256 = scanRes.SHA256
			if scanRes.Status != ScanStatusClean {
				if isHashAllowed(scanRes.SHA256, req.TrustedHashes, p.scanner) {
					p.logger.Warn().
						Str("operation", "rar_pipeline").
						Str("group", g.GroupName).
						Str("sha256", scanRes.SHA256).
						Msg("bypassing AV flag because archive SHA-256 is in false-positive allowlist")
					res.ScanStatus = ScanStatusClean
					continue
				}
				res.SkippedReason = fmt.Sprintf("virus_scan_%s", scanRes.Status)
				res.Error = scanRes.ThreatInfo
				p.logger.Warn().
					Str("operation", "rar_pipeline").
					Str("group", g.GroupName).
					Str("volume", vol).
					Str("status", string(scanRes.Status)).
					Msg("skipping extraction and preserving archive due to virus scan result")
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
		}
	}

	// Step 2: Dry-run short-circuit after optional scan.
	if req.DryRun {
		res.SkippedReason = "dry_run"
		if g.Warning != "" {
			res.Error = g.Warning
		}
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	// Step 2b: Pre-inspect archive entries for Zip-Slip / path traversal before extraction.
	if err := validateArchiveSafety(ctx, extractorPath, extractorKind, g.EntryArchive, req.Password); err != nil {
		res.Error = err.Error()
		res.SkippedReason = "unsafe_archive_entry"
		p.logger.Error().Err(err).Str("group", g.GroupName).Msg("blocked archive extraction due to unsafe entry path")
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	// Step 3: Extract into an isolated staging directory so extracted files are strictly
	// tracked and never confused with pre-existing files in absOutput.
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		res.Error = fmt.Sprintf("create staging directory: %v", err)
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}
	defer func() {
		_ = os.RemoveAll(stageDir)
	}()

	var deletedVols []bool
	var rollingFreed int64
	var extractErr error
	if req.DeleteAfterExtract && req.RollingVolumeDelete && extractorKind == "unrar" && len(g.AllVolumes) > 1 {
		deletedVols, rollingFreed, extractErr = p.runUnrarWithRollingDelete(ctx, extractorPath, g.AllVolumes, stageDir, req.Password)
	} else {
		extractErr = runExtractor(ctx, extractorPath, extractorKind, g.EntryArchive, stageDir, req.Password)
	}
	if extractErr != nil {
		res.FreedBytes = rollingFreed
		res.Error = extractErr.Error()
		p.logger.Error().Err(extractErr).Str("group", g.GroupName).Str("archive", g.EntryArchive).Msg("archive extraction failed; keeping remaining source archive(s)")
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	stagedFiles, err := collectSafeStagedFiles(stageDir)
	if err != nil {
		res.FreedBytes = rollingFreed
		res.Error = err.Error()
		p.logger.Error().Err(err).Str("group", g.GroupName).Msg("extracted output verification failed; keeping remaining source archive(s)")
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}
	res.Extracted = true
	res.ExtractedFilesCount = len(stagedFiles)

	// Step 4: Delete remaining source .rar volume(s) immediately after verified extraction.
	if req.DeleteAfterExtract {
		freed := rollingFreed
		allDeleted := true
		for i, vol := range g.AllVolumes {
			if i < len(deletedVols) && deletedVols[i] {
				continue
			}
			removedSize, remErr := removeVolumeWithRetry(vol, 5, 50*time.Millisecond)
			if remErr != nil {
				allDeleted = false
				p.logger.Error().Err(remErr).Str("volume", vol).Msg("failed to delete source RAR volume after extraction")
				res.Error = fmt.Sprintf("extracted ok, but failed to delete %s: %v", vol, remErr)
				break
			}
			freed += removedSize
		}
		res.FreedBytes = freed
		res.Deleted = allDeleted
		if diskInfo, err := getDiskFreeSpace(absOutput); err == nil {
			res.FreeSpaceAfter = diskInfo.FreeBytes
		}
		if allDeleted {
			p.logger.Info().
				Str("operation", "rar_pipeline").
				Str("group", g.GroupName).
				Int("extracted_files", len(stagedFiles)).
				Str("freed", FormatBytes(freed)).
				Str("free_after", FormatBytes(res.FreeSpaceAfter)).
				Msg("extracted and deleted RAR group to reclaim storage")
		}
	}

	// Step 5: Sync newly extracted files either into the combined output stream or into absOutput.
	if combineSink != nil {
		for _, fPath := range stagedFiles {
			if ctx.Err() != nil {
				res.Error = ctx.Err().Error()
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
			if err := combineSink.appendFile(ctx, fPath); err != nil {
				res.Error = err.Error()
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
			if req.DeleteAfterExtract {
				_ = os.Remove(fPath)
			} else if err := moveStagedFileToOutput(stageDir, fPath, absOutput); err != nil {
				res.Error = err.Error()
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
		}
	} else {
		for _, fPath := range stagedFiles {
			if err := moveStagedFileToOutput(stageDir, fPath, absOutput); err != nil {
				res.Error = err.Error()
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
		}
	}

	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

func resolveArchiveGroups(sourceDir string, sourceFiles []string) ([]RarGroup, string, error) {
	if len(sourceFiles) > 0 {
		groups, err := discoverRarGroupsFromPaths(sourceFiles)
		if err != nil {
			return nil, "", err
		}
		absDir := ""
		if strings.TrimSpace(sourceDir) != "" {
			if d, err := filepath.Abs(sourceDir); err == nil {
				absDir = d
			}
		}
		return groups, absDir, nil
	}

	absSource, err := filepath.Abs(sourceDir)
	if err != nil {
		return nil, "", fmt.Errorf("resolve source_dir %q: %w", sourceDir, err)
	}
	info, err := os.Stat(absSource)
	if err != nil {
		return nil, "", fmt.Errorf("stat source_dir %q: %w", absSource, err)
	}
	if !info.IsDir() {
		if strings.ToLower(filepath.Ext(absSource)) != ".rar" {
			return nil, "", fmt.Errorf("source path %q is neither a directory nor a .rar archive", absSource)
		}
		groups, err := discoverRarGroupsFromPaths([]string{absSource})
		return groups, filepath.Dir(absSource), err
	}

	groups, err := discoverRarGroups(absSource)
	return groups, absSource, err
}

// discoverRarGroups finds .rar files in sourceDir, groups multi-volume .partN.rar sets
// by directory and base name so they are extracted together, and returns them sorted numerically.
func discoverRarGroups(sourceDir string) ([]RarGroup, error) {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, fmt.Errorf("read source_dir %q: %w", sourceDir, err)
	}

	var paths []string
	sizeMap := make(map[string]int64, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.ToLower(filepath.Ext(name)) != ".rar" {
			continue
		}
		fullPath := filepath.Join(sourceDir, name)
		paths = append(paths, fullPath)
		if info, err := e.Info(); err == nil {
			sizeMap[fullPath] = info.Size()
		}
	}

	return groupRarPaths(paths, sizeMap)
}

func discoverRarGroupsFromPaths(rawPaths []string) ([]RarGroup, error) {
	seen := make(map[string]struct{}, len(rawPaths))
	var paths []string
	sizeMap := make(map[string]int64, len(rawPaths))

	for _, raw := range rawPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		absPath, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, fmt.Errorf("resolve archive %q: %w", raw, err)
		}
		key := strings.ToLower(filepath.Clean(absPath))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		info, err := os.Stat(absPath)
		if err != nil {
			return nil, fmt.Errorf("stat archive %q: %w", absPath, err)
		}
		if info.IsDir() {
			dirGroups, err := discoverRarGroups(absPath)
			if err != nil {
				return nil, err
			}
			for _, dg := range dirGroups {
				for _, v := range dg.AllVolumes {
					vKey := strings.ToLower(filepath.Clean(v))
					if _, dup := seen[vKey]; !dup {
						seen[vKey] = struct{}{}
						paths = append(paths, v)
						if st, stErr := os.Stat(v); stErr == nil {
							sizeMap[v] = st.Size()
						}
					}
				}
			}
			continue
		}
		if strings.ToLower(filepath.Ext(absPath)) != ".rar" {
			return nil, fmt.Errorf("file %q is not a .rar archive", absPath)
		}
		paths = append(paths, absPath)
		sizeMap[absPath] = info.Size()
	}

	return groupRarPaths(paths, sizeMap)
}

func groupRarPaths(paths []string, sizeMap map[string]int64) ([]RarGroup, error) {
	type multiKey struct {
		dir  string
		base string
	}
	multiMap := make(map[multiKey][]string)
	multiDisplayName := make(map[multiKey]string)
	var singles []string

	for _, fullPath := range paths {
		name := filepath.Base(fullPath)
		if m := multiVolumePartRegex.FindStringSubmatch(name); len(m) == 3 {
			key := multiKey{
				dir:  strings.ToLower(filepath.Dir(fullPath)),
				base: strings.ToLower(m[1]),
			}
			multiMap[key] = append(multiMap[key], fullPath)
			if _, ok := multiDisplayName[key]; !ok {
				multiDisplayName[key] = strings.ToLower(m[1])
			}
		} else {
			singles = append(singles, fullPath)
		}
	}

	groups := make([]RarGroup, 0, len(multiMap)+len(singles))

	for key, vols := range multiMap {
		sort.Slice(vols, func(i, j int) bool {
			mi := multiVolumePartRegex.FindStringSubmatch(filepath.Base(vols[i]))
			mj := multiVolumePartRegex.FindStringSubmatch(filepath.Base(vols[j]))
			if len(mi) == 3 && len(mj) == 3 {
				ni, errI := strconv.Atoi(mi[2])
				nj, errJ := strconv.Atoi(mj[2])
				if errI == nil && errJ == nil && ni != nj {
					return ni < nj
				}
			}
			return vols[i] < vols[j]
		})
		var total int64
		for _, v := range vols {
			if sz, ok := sizeMap[v]; ok {
				total += sz
			} else if st, err := os.Stat(v); err == nil {
				total += st.Size()
			}
		}
		warning := ""
		if firstMatch := multiVolumePartRegex.FindStringSubmatch(filepath.Base(vols[0])); len(firstMatch) == 3 {
			if partNum, err := strconv.Atoi(firstMatch[2]); err == nil && partNum > 1 {
				warning = fmt.Sprintf("starts at part %d (missing part 1 volume)", partNum)
			}
		}
		groups = append(groups, RarGroup{
			GroupName:    multiDisplayName[key],
			EntryArchive: vols[0],
			AllVolumes:   vols,
			TotalBytes:   total,
			TotalHuman:   FormatBytes(total),
			IsMultiPart:  len(vols) > 1,
			Warning:      warning,
		})
	}

	sort.Strings(singles)
	for _, sPath := range singles {
		size := sizeMap[sPath]
		if size == 0 {
			if st, err := os.Stat(sPath); err == nil {
				size = st.Size()
			}
		}
		groups = append(groups, RarGroup{
			GroupName:    filepath.Base(sPath),
			EntryArchive: sPath,
			AllVolumes:   []string{sPath},
			TotalBytes:   size,
			TotalHuman:   FormatBytes(size),
			IsMultiPart:  false,
		})
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].EntryArchive < groups[j].EntryArchive
	})

	return groups, nil
}

// validateArchiveSafety inspects archive entry names before extracting to prevent Zip-Slip
// path traversal (`..`, rooted paths, or Windows drive-qualified entry paths).
func validateArchiveSafety(ctx context.Context, extractorPath, kind, archivePath, password string) error {
	if err := validateCLIArg(archivePath, "archive_path", true); err != nil {
		return err
	}
	if kind != "unrar" {
		// For 7z, rely on staging isolation + post-extract path boundary validation.
		return nil
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	args := []string{"lb"}
	if password != "" {
		args = append(args, "-p"+password)
	} else {
		args = append(args, "-p-")
	}
	args = append(args, "--", archivePath)

	out, err := exec.CommandContext(cmdCtx, extractorPath, args...).Output()
	if err != nil {
		// Let runExtractor surface the authoritative extraction/password error if listing fails.
		return nil
	}

	for _, rawLine := range strings.Split(string(out), "\n") {
		entry := strings.TrimSpace(rawLine)
		if entry == "" {
			continue
		}
		norm := strings.ReplaceAll(entry, `\`, `/`)
		if strings.HasPrefix(norm, "/") || (len(norm) >= 2 && norm[1] == ':') {
			return fmt.Errorf("unsafe absolute entry path in archive: %q", entry)
		}
		for _, seg := range strings.Split(norm, "/") {
			if seg == ".." {
				return fmt.Errorf("unsafe path traversal segment in archive: %q", entry)
			}
		}
	}
	return nil
}

// runExtractor invokes UnRAR.exe or 7z.exe to extract archivePath into outputDir,
// overwriting existing files non-interactively (-o+ -y).
func runExtractor(ctx context.Context, extractorPath, kind, archivePath, outputDir, password string) error {
	if err := validateCLIArg(archivePath, "archive_path", true); err != nil {
		return err
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()

	var args []string
	if kind == "7z" {
		args = []string{"x", "-y", "-o" + outputDir}
		if password != "" {
			args = append(args, "-p"+password)
		} else {
			args = append(args, "-p-")
		}
		args = append(args, "--", archivePath)
	} else {
		// UnRAR.exe syntax: UnRAR.exe x -o+ -y [-p<pass>|-p-] -- <archive> <dest\>
		args = []string{"x", "-o+", "-y"}
		if password != "" {
			args = append(args, "-p"+password)
		} else {
			args = append(args, "-p-")
		}
		destWithSlash := outputDir
		if !strings.HasSuffix(destWithSlash, string(os.PathSeparator)) {
			destWithSlash += string(os.PathSeparator)
		}
		args = append(args, "--", archivePath, destWithSlash)
	}

	cmd := exec.CommandContext(cmdCtx, extractorPath, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s failed for %q: %w (output: %s)", filepath.Base(extractorPath), archivePath, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// runUnrarWithRollingDelete streams UnRAR.exe stdout and deletes each completed
// .partN.rar volume immediately as UnRAR advances to "Extracting from <next_volume>",
// keeping peak disk usage bounded to roughly one volume instead of the entire set.
func (p *RarPipelineService) runUnrarWithRollingDelete(
	ctx context.Context,
	extractorPath string,
	volumes []string,
	outputDir string,
	password string,
) ([]bool, int64, error) {
	entryArchive := volumes[0]
	if err := validateCLIArg(entryArchive, "archive_path", true); err != nil {
		return nil, 0, err
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()

	args := []string{"x", "-o+", "-y"}
	if password != "" {
		args = append(args, "-p"+password)
	} else {
		args = append(args, "-p-")
	}
	destWithSlash := outputDir
	if !strings.HasSuffix(destWithSlash, string(os.PathSeparator)) {
		destWithSlash += string(os.PathSeparator)
	}
	args = append(args, "--", entryArchive, destWithSlash)

	cmd := exec.CommandContext(cmdCtx, extractorPath, args...)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &limitedBuffer{buf: &stderrBuf, limit: 8192}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, fmt.Errorf("create UnRAR stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, fmt.Errorf("start UnRAR: %w", err)
	}

	volIndex := make(map[string]int, len(volumes))
	for i, v := range volumes {
		if abs, absErr := filepath.Abs(v); absErr == nil {
			volIndex[strings.ToLower(filepath.Clean(abs))] = i
		}
		volIndex[strings.ToLower(filepath.Clean(v))] = i
	}
	deletedVols := make([]bool, len(volumes))
	var rollingFreed int64

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	scanner.Split(scanCRLFOrLF)
	var lastLines []string

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lastLines = append(lastLines, line)
		if len(lastLines) > 10 {
			lastLines = lastLines[1:]
		}
		if strings.HasPrefix(line, "Extracting from ") {
			volPath := strings.TrimSpace(strings.TrimPrefix(line, "Extracting from "))
			if idx, ok := volIndex[strings.ToLower(filepath.Clean(volPath))]; ok && idx > 0 {
				for i := 0; i < idx; i++ {
					if deletedVols[i] {
						continue
					}
					removedSize, remErr := removeVolumeWithRetry(volumes[i], 6, 75*time.Millisecond)
					if remErr == nil {
						deletedVols[i] = true
						rollingFreed += removedSize
						p.logger.Info().
							Str("operation", "rar_rolling_delete").
							Str("volume", volumes[i]).
							Str("freed", FormatBytes(removedSize)).
							Msg("reclaimed completed RAR volume mid-extraction")
					} else {
						p.logger.Warn().
							Err(remErr).
							Str("volume", volumes[i]).
							Msg("could not delete completed RAR volume mid-extraction; will retry after extraction finishes")
					}
				}
			}
		}
	}

	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	if waitErr != nil || scanErr != nil {
		errDetail := strings.TrimSpace(stderrBuf.String())
		if errDetail == "" && len(lastLines) > 0 {
			errDetail = strings.Join(lastLines, " | ")
		}
		if waitErr != nil {
			return deletedVols, rollingFreed, fmt.Errorf("%s failed for %q: %w (output: %s)", filepath.Base(extractorPath), entryArchive, waitErr, errDetail)
		}
		return deletedVols, rollingFreed, fmt.Errorf("read UnRAR output for %q: %w", entryArchive, scanErr)
	}

	return deletedVols, rollingFreed, nil
}

func scanCRLFOrLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' || data[i] == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func removeVolumeWithRetry(vol string, attempts int, delay time.Duration) (int64, error) {
	st, statErr := os.Stat(vol)
	var size int64
	if statErr == nil {
		size = st.Size()
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := os.Remove(vol); err == nil {
			return size, nil
		} else {
			lastErr = err
		}
		if i < attempts-1 {
			time.Sleep(delay)
		}
	}
	return 0, lastErr
}

func collectSafeStagedFiles(stageDir string) ([]string, error) {
	absStage, err := filepath.Abs(stageDir)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(absStage, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive extracted unsupported symlink %q", d.Name())
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(absStage, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("extracted file escaped staging directory: %q", path)
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func moveStagedFileToOutput(stageDir, stagedPath, absOutput string) error {
	rel, err := filepath.Rel(stageDir, stagedPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid staged relative path for %q", stagedPath)
	}
	destPath := filepath.Join(absOutput, rel)
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return fmt.Errorf("create destination directory for %q: %w", destPath, err)
	}
	// Replace pre-existing target if present (matching -o+ / -y semantics).
	if _, err := os.Lstat(destPath); err == nil {
		if err := os.Remove(destPath); err != nil {
			return fmt.Errorf("replace existing output file %q: %w", destPath, err)
		}
	}
	if err := os.Rename(stagedPath, destPath); err != nil {
		return fmt.Errorf("move extracted file to %q: %w", destPath, err)
	}
	return nil
}

type combineWriter struct {
	finalPath string
	tmpPath   string
	outFile   *os.File
	buf       []byte
	written   int64
	pieces    int
}

func newCombineWriter(combinePath string) (*combineWriter, error) {
	absCombine, err := filepath.Abs(combinePath)
	if err != nil {
		return nil, fmt.Errorf("resolve combine_file_path %q: %w", combinePath, err)
	}
	if err := os.MkdirAll(filepath.Dir(absCombine), 0o755); err != nil {
		return nil, fmt.Errorf("create parent dir for %q: %w", absCombine, err)
	}
	tmpPath := absCombine + ".diskforge-tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open combined output %q: %w", tmpPath, err)
	}
	return &combineWriter{
		finalPath: absCombine,
		tmpPath:   tmpPath,
		outFile:   f,
		buf:       make([]byte, 1024*1024),
	}, nil
}

func (cw *combineWriter) appendFile(ctx context.Context, fPath string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	inFile, err := os.Open(fPath)
	if err != nil {
		return fmt.Errorf("open extracted piece %q: %w", fPath, err)
	}
	n, copyErr := io.CopyBuffer(cw.outFile, inFile, cw.buf)
	_ = inFile.Close()
	if copyErr != nil {
		return fmt.Errorf("append %q to combined file: %w", fPath, copyErr)
	}
	cw.written += n
	cw.pieces++
	return nil
}

func (cw *combineWriter) commit() (int64, int, error) {
	if err := cw.outFile.Close(); err != nil {
		_ = os.Remove(cw.tmpPath)
		return cw.written, cw.pieces, fmt.Errorf("close combined output %q: %w", cw.finalPath, err)
	}
	if err := os.Rename(cw.tmpPath, cw.finalPath); err != nil {
		_ = os.Remove(cw.tmpPath)
		return cw.written, cw.pieces, fmt.Errorf("finalize combined output %q: %w", cw.finalPath, err)
	}
	return cw.written, cw.pieces, nil
}

func (cw *combineWriter) abort() {
	if cw.outFile != nil {
		_ = cw.outFile.Close()
	}
	_ = os.Remove(cw.tmpPath)
}

// combineExtractedFiles streams all files in outputDir in sorted path order into combinePath
// using a fixed 1 MiB buffer (constant memory). Kept for standalone/test utility usage.
func (p *RarPipelineService) combineExtractedFiles(ctx context.Context, outputDir, combinePath string, deletePieces bool) (int64, error) {
	absCombine, err := filepath.Abs(combinePath)
	if err != nil {
		return 0, fmt.Errorf("resolve combine_file_path %q: %w", combinePath, err)
	}
	if err := os.MkdirAll(filepath.Dir(absCombine), 0o755); err != nil {
		return 0, fmt.Errorf("create parent dir for %q: %w", absCombine, err)
	}

	combineInfo, statCombineErr := os.Stat(absCombine)

	var files []string
	err = filepath.WalkDir(outputDir, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Clean(path), filepath.Clean(absCombine)) {
			return nil
		}
		if statCombineErr == nil {
			if info, err := d.Info(); err == nil && os.SameFile(info, combineInfo) {
				return nil
			}
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("walk extracted files in %q: %w", outputDir, err)
	}
	sort.Strings(files)

	cw, err := newCombineWriter(absCombine)
	if err != nil {
		return 0, err
	}
	committed := false
	defer func() {
		if !committed {
			cw.abort()
		}
	}()

	for _, fPath := range files {
		if err := cw.appendFile(ctx, fPath); err != nil {
			return cw.written, err
		}
		if deletePieces {
			if remErr := os.Remove(fPath); remErr != nil {
				p.logger.Warn().Err(remErr).Str("piece", fPath).Msg("failed to remove intermediate extracted piece")
			}
		}
	}

	written, pieces, err := cw.commit()
	if err != nil {
		return written, err
	}
	committed = true

	p.logger.Info().
		Str("operation", "rar_combine").
		Str("combine_file", absCombine).
		Int("pieces", pieces).
		Int64("total_bytes", written).
		Str("total_human", FormatBytes(written)).
		Msg("combined extracted files into single output")

	return written, nil
}

// isHashAllowed checks whether sha256 matches either the per-request TrustedHashes
// or the persisted false-positive allowlist in VirusScannerService.
func isHashAllowed(sha256 string, reqTrusted []string, scanner *VirusScannerService) bool {
	if sha256 == "" {
		return false
	}
	if scanner != nil && scanner.IsTrusted(sha256) {
		return true
	}
	for _, h := range reqTrusted {
		if strings.EqualFold(strings.TrimSpace(h), sha256) {
			return true
		}
	}
	return false
}
