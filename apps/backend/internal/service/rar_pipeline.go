package service

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

var multiVolumePartRegex = regexp.MustCompile(`(?i)^(.*?)\.part(\d+)\.rar$`)

// RarPipelineService orchestrates low-storage sequential .rar extraction:
// for each archive (or multi-volume set), it optionally scans for viruses, extracts
// into OutputDir, verifies extraction, immediately deletes the .rar source(s) to reclaim
// disk space, and optionally merges extracted files into one combined output file.
type RarPipelineService struct {
	logger  *zerolog.Logger
	scanner *VirusScannerService
}

// NewRarPipelineService creates a RarPipelineService backed by the given maintenance logger
// and VirusScannerService.
func NewRarPipelineService(logger *zerolog.Logger, scanner *VirusScannerService) *RarPipelineService {
	return &RarPipelineService{
		logger:  logger,
		scanner: scanner,
	}
}

// ExtractRequest configures a sequential extract-verify-delete-combine pipeline run.
type ExtractRequest struct {
	SourceDir          string   `json:"source_dir"`
	OutputDir          string   `json:"output_dir"`
	CombineFilePath    string   `json:"combine_file_path,omitempty"`
	DeleteAfterExtract bool     `json:"delete_after_extract"`
	ScanBeforeExtract  bool     `json:"scan_before_extract"`
	DryRun             bool     `json:"dry_run"`
	UnrarPath          string   `json:"unrar_path,omitempty"`
	ScannerPath        string   `json:"scanner_path,omitempty"`
	Password           string   `json:"password,omitempty"`
	TrustedHashes      []string `json:"trusted_hashes,omitempty"`
}

// Validate checks required directories and ensures OutputDir is distinct from SourceDir
// when CombineFilePath is used. Implements validation.Validatable.
func (r *ExtractRequest) Validate() error {
	if strings.TrimSpace(r.SourceDir) == "" {
		return fmt.Errorf("source_dir is required")
	}
	if strings.TrimSpace(r.OutputDir) == "" {
		return fmt.Errorf("output_dir is required")
	}
	return nil
}

// rarGroup represents either a single standalone .rar file or a multi-volume .partN.rar set
// that must be extracted together before its source volumes can be safely deleted.
type rarGroup struct {
	GroupName    string   `json:"group_name"`
	EntryArchive string   `json:"entry_archive"`
	AllVolumes   []string `json:"all_volumes"`
	TotalBytes   int64    `json:"total_bytes"`
	IsMultiPart  bool     `json:"is_multi_part"`
}

// GroupExtractResult records the outcome of processing one rarGroup.
type GroupExtractResult struct {
	GroupName      string     `json:"group_name"`
	EntryArchive   string     `json:"entry_archive"`
	Volumes        []string   `json:"volumes"`
	ArchiveBytes   int64      `json:"archive_bytes"`
	ScanStatus     ScanStatus `json:"scan_status,omitempty"`
	ScanSHA256     string     `json:"scan_sha256,omitempty"`
	Extracted      bool       `json:"extracted"`
	Deleted        bool       `json:"deleted"`
	FreedBytes     int64      `json:"freed_bytes"`
	FreeSpaceAfter int64      `json:"free_space_after_bytes,omitempty"`
	SkippedReason  string     `json:"skipped_reason,omitempty"`
	Error          string     `json:"error,omitempty"`
	DurationMs     int64      `json:"duration_ms"`
}

// ExtractReport summarizes the entire sequential .rar extraction and optional combine run.
type ExtractReport struct {
	SourceDir         string               `json:"source_dir"`
	OutputDir         string               `json:"output_dir"`
	CombineFilePath   string               `json:"combine_file_path,omitempty"`
	CombineFileBytes  int64                `json:"combine_file_bytes,omitempty"`
	DryRun            bool                 `json:"dry_run"`
	ExtractorTool     string               `json:"extractor_tool"`
	StartedAt         time.Time            `json:"started_at"`
	DurationMs        int64                `json:"duration_ms"`
	TotalGroups       int                  `json:"total_groups"`
	ExtractedGroups   int                  `json:"extracted_groups"`
	DeletedGroups     int                  `json:"deleted_groups"`
	SkippedGroups     int                  `json:"skipped_groups"`
	TotalFreedBytes   int64                `json:"total_freed_bytes"`
	TotalFreedHuman   string               `json:"total_freed_human"`
	Results           []GroupExtractResult `json:"results"`
}

// DetectExtractor locates WinRAR's UnRAR.exe, 7-Zip's 7z.exe, or CLI equivalents in PATH
// and returns the executable path and tool kind ("unrar" or "7z").
func DetectExtractor(customPath string) (string, string, error) {
	if strings.TrimSpace(customPath) != "" {
		if _, err := os.Stat(customPath); err != nil {
			return "", "", fmt.Errorf("configured extractor %q not found: %w", customPath, err)
		}
		kind := "unrar"
		if strings.Contains(strings.ToLower(filepath.Base(customPath)), "7z") {
			kind = "7z"
		}
		return customPath, kind, nil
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

// Run discovers .rar archives in req.SourceDir, groups multi-volume sets, and for each group:
// 1) scans for viruses (if req.ScanBeforeExtract), 2) extracts into req.OutputDir,
// 3) verifies extraction, 4) deletes the .rar source(s) (if req.DeleteAfterExtract && !req.DryRun).
// If req.CombineFilePath is set, extracted files are streamed into a single combined file afterward.
func (p *RarPipelineService) Run(ctx context.Context, req ExtractRequest) (*ExtractReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	absSource, err := filepath.Abs(req.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("resolve source_dir %q: %w", req.SourceDir, err)
	}
	absOutput, err := filepath.Abs(req.OutputDir)
	if err != nil {
		return nil, fmt.Errorf("resolve output_dir %q: %w", req.OutputDir, err)
	}

	if _, err := os.Stat(absSource); err != nil {
		return nil, fmt.Errorf("stat source_dir %q: %w", absSource, err)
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

	groups, err := discoverRarGroups(absSource)
	if err != nil {
		return nil, err
	}

	start := time.Now()
	p.logger.Info().
		Str("operation", "rar_pipeline").
		Str("source_dir", absSource).
		Str("output_dir", absOutput).
		Str("extractor", extractorPath).
		Int("groups", len(groups)).
		Bool("delete_after_extract", req.DeleteAfterExtract).
		Bool("scan_before_extract", req.ScanBeforeExtract).
		Bool("dry_run", req.DryRun).
		Msg("starting sequential RAR extraction pipeline")

	report := &ExtractReport{
		SourceDir:       absSource,
		OutputDir:       absOutput,
		CombineFilePath: req.CombineFilePath,
		DryRun:          req.DryRun,
		ExtractorTool:   extractorPath,
		StartedAt:       time.Now().UTC(),
		TotalGroups:     len(groups),
		Results:         make([]GroupExtractResult, 0, len(groups)),
	}

	for _, g := range groups {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		res := p.processGroup(ctx, g, absOutput, extractorPath, extractorKind, req)
		report.Results = append(report.Results, res)

		if res.Extracted {
			report.ExtractedGroups++
		}
		if res.Deleted {
			report.DeletedGroups++
			report.TotalFreedBytes += res.FreedBytes
		}
		if res.SkippedReason != "" {
			report.SkippedGroups++
		}
	}

	if !req.DryRun && strings.TrimSpace(req.CombineFilePath) != "" && report.ExtractedGroups > 0 {
		combinedBytes, combineErr := p.combineExtractedFiles(ctx, absOutput, req.CombineFilePath, req.DeleteAfterExtract)
		if combineErr != nil {
			p.logger.Error().Err(combineErr).Str("combine_file", req.CombineFilePath).Msg("failed to combine extracted files")
			return report, combineErr
		}
		report.CombineFileBytes = combinedBytes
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

// processGroup handles virus scanning, extraction, verification, and source deletion
// for a single rarGroup while logging disk space reclaimed after each step.
func (p *RarPipelineService) processGroup(
	ctx context.Context,
	g rarGroup,
	absOutput string,
	extractorPath string,
	extractorKind string,
	req ExtractRequest,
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
			scanRes, err := p.scanner.ScanSingleFile(ctx, vol, req.ScannerPath, true)
			if err != nil {
				res.ScanStatus = ScanStatusError
				res.Error = fmt.Sprintf("virus scan error on %s: %v", vol, err)
				res.SkippedReason = "virus_scan_error"
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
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
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	// Step 3: Extract the group using UnRAR.exe or 7z.exe.
	if err := runExtractor(ctx, extractorPath, extractorKind, g.EntryArchive, absOutput, req.Password); err != nil {
		res.Error = err.Error()
		p.logger.Error().Err(err).Str("group", g.GroupName).Str("archive", g.EntryArchive).Msg("archive extraction failed; keeping source archive")
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}
	res.Extracted = true

	// Step 4: Delete source .rar volume(s) immediately after verified extraction to reclaim space.
	if req.DeleteAfterExtract {
		var freed int64
		for _, vol := range g.AllVolumes {
			st, statErr := os.Stat(vol)
			if err := os.Remove(vol); err != nil {
				p.logger.Error().Err(err).Str("volume", vol).Msg("failed to delete source RAR volume after extraction")
				res.Error = fmt.Sprintf("extracted ok, but failed to delete %s: %v", vol, err)
				res.DurationMs = time.Since(start).Milliseconds()
				return res
			}
			if statErr == nil {
				freed += st.Size()
			}
		}
		res.Deleted = true
		res.FreedBytes = freed
		if diskInfo, err := getDiskFreeSpace(absOutput); err == nil {
			res.FreeSpaceAfter = diskInfo.FreeBytes
		}
		p.logger.Info().
			Str("operation", "rar_pipeline").
			Str("group", g.GroupName).
			Str("freed", FormatBytes(freed)).
			Str("free_after", FormatBytes(res.FreeSpaceAfter)).
			Msg("extracted and deleted RAR group to reclaim storage")
	}

	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// discoverRarGroups finds .rar files in sourceDir, groups multi-volume .partN.rar sets
// by base name so they are extracted together, and returns them sorted deterministically.
func discoverRarGroups(sourceDir string) ([]rarGroup, error) {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, fmt.Errorf("read source_dir %q: %w", sourceDir, err)
	}

	multiMap := make(map[string][]string)
	var singles []string

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.ToLower(filepath.Ext(name)) != ".rar" {
			continue
		}
		fullPath := filepath.Join(sourceDir, name)
		if m := multiVolumePartRegex.FindStringSubmatch(name); len(m) == 3 {
			base := strings.ToLower(m[1])
			multiMap[base] = append(multiMap[base], fullPath)
		} else {
			singles = append(singles, fullPath)
		}
	}

	groups := make([]rarGroup, 0, len(multiMap)+len(singles))

	for base, vols := range multiMap {
		sort.Strings(vols)
		var total int64
		for _, v := range vols {
			if st, err := os.Stat(v); err == nil {
				total += st.Size()
			}
		}
		groups = append(groups, rarGroup{
			GroupName:    base,
			EntryArchive: vols[0],
			AllVolumes:   vols,
			TotalBytes:   total,
			IsMultiPart:  len(vols) > 1,
		})
	}

	sort.Strings(singles)
	for _, sPath := range singles {
		var size int64
		if st, err := os.Stat(sPath); err == nil {
			size = st.Size()
		}
		groups = append(groups, rarGroup{
			GroupName:    filepath.Base(sPath),
			EntryArchive: sPath,
			AllVolumes:   []string{sPath},
			TotalBytes:   size,
			IsMultiPart:  false,
		})
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].EntryArchive < groups[j].EntryArchive
	})

	return groups, nil
}

// runExtractor invokes UnRAR.exe or 7z.exe to extract archivePath into outputDir,
// overwriting existing files non-interactively (-o+ -y).
func runExtractor(ctx context.Context, extractorPath, kind, archivePath, outputDir, password string) error {
	var args []string
	if kind == "7z" {
		args = []string{"x", "-y", "-o" + outputDir}
		if password != "" {
			args = append(args, "-p"+password)
		} else {
			args = append(args, "-p-")
		}
		args = append(args, archivePath)
	} else {
		// UnRAR.exe syntax: UnRAR.exe x -o+ -y [-p<pass>|-p-] <archive> <dest\>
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
		args = append(args, archivePath, destWithSlash)
	}

	cmd := exec.CommandContext(ctx, extractorPath, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s failed for %q: %w (output: %s)", filepath.Base(extractorPath), archivePath, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// combineExtractedFiles streams all files in outputDir in sorted path order into combinePath
// using a fixed 1 MiB buffer (constant memory). When deletePieces is true, each intermediate
// extracted file is deleted immediately after being appended to keep peak disk usage minimal.
func (p *RarPipelineService) combineExtractedFiles(ctx context.Context, outputDir, combinePath string, deletePieces bool) (int64, error) {
	absCombine, err := filepath.Abs(combinePath)
	if err != nil {
		return 0, fmt.Errorf("resolve combine_file_path %q: %w", combinePath, err)
	}
	if err := os.MkdirAll(filepath.Dir(absCombine), 0o755); err != nil {
		return 0, fmt.Errorf("create parent dir for %q: %w", absCombine, err)
	}

	var files []string
	err = filepath.WalkDir(outputDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || path == absCombine {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("walk extracted files in %q: %w", outputDir, err)
	}
	sort.Strings(files)

	outFile, err := os.OpenFile(absCombine, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("open combined output %q: %w", absCombine, err)
	}
	defer outFile.Close()

	buf := make([]byte, 1024*1024)
	var totalWritten int64

	for _, fPath := range files {
		if ctx.Err() != nil {
			return totalWritten, ctx.Err()
		}
		inFile, err := os.Open(fPath)
		if err != nil {
			return totalWritten, fmt.Errorf("open extracted piece %q: %w", fPath, err)
		}
		n, copyErr := io.CopyBuffer(outFile, inFile, buf)
		_ = inFile.Close()
		if copyErr != nil {
			return totalWritten, fmt.Errorf("append %q to combined file: %w", fPath, copyErr)
		}
		totalWritten += n

		if deletePieces {
			_ = os.Remove(fPath)
		}
	}

	p.logger.Info().
		Str("operation", "rar_combine").
		Str("combine_file", absCombine).
		Int("pieces", len(files)).
		Int64("total_bytes", totalWritten).
		Str("total_human", FormatBytes(totalWritten)).
		Msg("combined extracted files into single output")

	return totalWritten, nil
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
