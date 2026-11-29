package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// ScanStatus represents the outcome of scanning a single file for malware.
type ScanStatus string

const (
	ScanStatusClean    ScanStatus = "clean"
	ScanStatusInfected ScanStatus = "infected"
	ScanStatusError    ScanStatus = "error"
)

// TrustedHashEntry records a SHA-256 digest explicitly marked by the user as a
// false positive so the RAR extraction pipeline can safely bypass AV blocks for it.
type TrustedHashEntry struct {
	SHA256  string    `json:"sha256"`
	Note    string    `json:"note,omitempty"`
	AddedAt time.Time `json:"added_at"`
}

// QuarantineReport summarizes items currently isolated by Windows Defender.
type QuarantineReport struct {
	Supported     bool     `json:"supported"`
	RequiresAdmin bool     `json:"requires_admin"`
	RawOutput     string   `json:"raw_output"`
	Items         []string `json:"items"`
}

// VirusScannerService wraps local antivirus engines (Windows Defender MpCmdRun.exe
// or ClamAV clamscan) to scan .rar archives and extracted files before processing,
// and manages a false-positive SHA-256 allowlist + Defender quarantine inspection.
type VirusScannerService struct {
	logger        *zerolog.Logger
	trustMu       sync.RWMutex
	trustFilePath string
	trusted       map[string]TrustedHashEntry
}

// NewVirusScannerService creates a VirusScannerService that logs all scan verdicts
// and loads any persisted false-positive SHA-256 allowlist from logs/trusted_hashes.json.
func NewVirusScannerService(logger *zerolog.Logger) *VirusScannerService {
	svc := &VirusScannerService{
		logger:        logger,
		trustFilePath: filepath.Join("logs", "trusted_hashes.json"),
		trusted:       make(map[string]TrustedHashEntry),
	}
	svc.loadTrustedHashes()
	return svc
}

func (s *VirusScannerService) loadTrustedHashes() {
	data, err := os.ReadFile(s.trustFilePath)
	if err != nil {
		return
	}
	var entries []TrustedHashEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return
	}
	s.trustMu.Lock()
	defer s.trustMu.Unlock()
	for _, e := range entries {
		s.trusted[strings.ToLower(e.SHA256)] = e
	}
}

// TrustHash persists a SHA-256 digest to the false-positive allowlist so future
// scans/extractions for that exact archive are allowed.
func (s *VirusScannerService) TrustHash(hash, note string) error {
	clean := strings.ToLower(strings.TrimSpace(hash))
	if len(clean) != 64 {
		return fmt.Errorf("invalid SHA-256 hash %q", hash)
	}
	s.trustMu.Lock()
	s.trusted[clean] = TrustedHashEntry{
		SHA256:  clean,
		Note:    note,
		AddedAt: time.Now().UTC(),
	}
	entries := make([]TrustedHashEntry, 0, len(s.trusted))
	for _, e := range s.trusted {
		entries = append(entries, e)
	}
	s.trustMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.trustFilePath), 0o755); err == nil {
		if raw, err := json.MarshalIndent(entries, "", "  "); err == nil {
			_ = os.WriteFile(s.trustFilePath, raw, 0o644)
		}
	}
	s.logger.Warn().Str("operation", "trust_hash").Str("sha256", clean).Str("note", note).Msg("added SHA-256 to false-positive allowlist")
	return nil
}

// IsTrusted reports whether hash is in the false-positive allowlist.
func (s *VirusScannerService) IsTrusted(hash string) bool {
	if hash == "" {
		return false
	}
	s.trustMu.RLock()
	defer s.trustMu.RUnlock()
	_, ok := s.trusted[strings.ToLower(hash)]
	return ok
}

// ListTrustedHashes returns all SHA-256 digests currently in the false-positive allowlist.
func (s *VirusScannerService) ListTrustedHashes() []TrustedHashEntry {
	s.trustMu.RLock()
	defer s.trustMu.RUnlock()
	out := make([]TrustedHashEntry, 0, len(s.trusted))
	for _, e := range s.trusted {
		out = append(out, e)
	}
	return out
}

// ListDefenderQuarantine queries Windows Defender (MpCmdRun.exe -Restore -ListAll)
// for files isolated by real-time protection so users can inspect false positives.
func (s *VirusScannerService) ListDefenderQuarantine(ctx context.Context) (*QuarantineReport, error) {
	scannerPath, engine, err := DetectScanner("")
	if err != nil || engine != "defender" {
		return &QuarantineReport{
			Supported: false,
			RawOutput: "Windows Defender MpCmdRun.exe not available",
			Items:     []string{},
		}, nil
	}

	cmd := exec.CommandContext(ctx, scannerPath, "-Restore", "-ListAll")
	out, err := cmd.CombinedOutput()
	raw := strings.TrimSpace(string(out))
	lowerRaw := strings.ToLower(raw)

	if strings.Contains(lowerRaw, "administrator privilege") || strings.Contains(lowerRaw, "0x80070005") {
		return &QuarantineReport{
			Supported:     true,
			RequiresAdmin: true,
			RawOutput:     raw,
			Items:         []string{},
		}, nil
	}

	var items []string
	if err == nil {
		for _, line := range strings.Split(raw, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(strings.ToLower(trimmed), "no quarantined") {
				items = append(items, trimmed)
			}
		}
	}

	return &QuarantineReport{
		Supported:     true,
		RequiresAdmin: false,
		RawOutput:     raw,
		Items:         items,
	}, nil
}

// RestoreQuarantinedFile attempts to restore a false-positive file from Windows Defender
// quarantine using MpCmdRun.exe -Restore -Name <threatOrFileName>.
func (s *VirusScannerService) RestoreQuarantinedFile(ctx context.Context, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("quarantine item name is required")
	}
	scannerPath, engine, err := DetectScanner("")
	if err != nil || engine != "defender" {
		return "", fmt.Errorf("Windows Defender MpCmdRun.exe not available")
	}
	cmd := exec.CommandContext(ctx, scannerPath, "-Restore", "-Name", name)
	out, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if err != nil {
		return output, fmt.Errorf("restore failed (may require Administrator privileges): %w — %s", err, output)
	}
	s.logger.Warn().Str("operation", "defender_restore").Str("name", name).Msg("restored quarantined item from Windows Defender")
	return output, nil
}

// ScanRequest configures a virus scan against a file or directory.
type ScanRequest struct {
	TargetPath    string `json:"target_path" query:"target_path"`
	ScannerPath   string `json:"scanner_path,omitempty" query:"scanner_path"`
	RarOnly       bool   `json:"rar_only" query:"rar_only"`
	IncludeSHA256 bool   `json:"include_sha256" query:"include_sha256"`
}

// Validate checks that TargetPath is provided and non-empty.
// Implements validation.Validatable for Echo handler binding.
func (r *ScanRequest) Validate() error {
	if strings.TrimSpace(r.TargetPath) == "" {
		return fmt.Errorf("target_path is required")
	}
	return nil
}

// ScanFileResult holds the scan verdict, optional SHA-256 digest, archive contents
// preview, exact command/exit code, and engine output for one file.
type ScanFileResult struct {
	FilePath            string     `json:"file_path"`
	SizeBytes           int64      `json:"size_bytes"`
	SHA256              string     `json:"sha256,omitempty"`
	Status              ScanStatus `json:"status"`
	Engine              string     `json:"engine"`
	CommandExecuted     string     `json:"command_executed,omitempty"`
	ExitCode            int        `json:"exit_code"`
	ThreatInfo          string     `json:"threat_info,omitempty"`
	RawOutput           string     `json:"raw_output,omitempty"`
	ArchiveTotalEntries int        `json:"archive_total_entries,omitempty"`
	ArchiveEntries      []string   `json:"archive_entries,omitempty"`
	RiskyFiles          []string   `json:"risky_files,omitempty"`
	DurationMs          int64      `json:"duration_ms"`
}

// ScanReport aggregates per-file verdicts, engine metadata, signature version, and summary counts.
type ScanReport struct {
	TargetPath       string           `json:"target_path"`
	Engine           string           `json:"engine"`
	EnginePath       string           `json:"engine_path,omitempty"`
	ScanMethod       string           `json:"scan_method,omitempty"`
	SignatureVersion string           `json:"signature_version,omitempty"`
	SignatureUpdated string           `json:"signature_updated,omitempty"`
	ScannedAt        time.Time        `json:"scanned_at"`
	DurationMs       int64            `json:"duration_ms"`
	TotalFiles       int              `json:"total_files"`
	CleanCount       int              `json:"clean_count"`
	InfectedCount    int              `json:"infected_count"`
	ErrorCount       int              `json:"error_count"`
	Results          []ScanFileResult `json:"results"`
}

// DetectScanner locates an available antivirus CLI executable (Windows Defender MpCmdRun.exe
// or ClamAV clamscan) and returns its path and engine identifier ("defender" or "clamav").
// Fails if no supported scanner binary is found.
func DetectScanner(customPath string) (string, string, error) {
	if strings.TrimSpace(customPath) != "" {
		if _, err := os.Stat(customPath); err != nil {
			return "", "", fmt.Errorf("configured scanner %q not found: %w", customPath, err)
		}
		engine := "custom"
		lower := strings.ToLower(filepath.Base(customPath))
		if strings.Contains(lower, "mpcmdrun") {
			engine = "defender"
		} else if strings.Contains(lower, "clam") {
			engine = "clamav"
		}
		return customPath, engine, nil
	}

	defenderCandidates := []string{
		`C:\Program Files\Windows Defender\MpCmdRun.exe`,
		`C:\ProgramData\Microsoft\Windows Defender\Platform`,
	}
	if _, err := os.Stat(defenderCandidates[0]); err == nil {
		return defenderCandidates[0], "defender", nil
	}
	if p, err := exec.LookPath("MpCmdRun.exe"); err == nil {
		return p, "defender", nil
	}
	if p, err := exec.LookPath("clamscan"); err == nil {
		return p, "clamav", nil
	}

	return "", "", fmt.Errorf("no supported virus scanner found (checked Windows Defender MpCmdRun.exe and clamscan)")
}

// ScanPath scans a single file or recursively scans files in a directory (optionally
// filtered to .rar files when req.RarOnly is true) and returns a consolidated ScanReport.
func (s *VirusScannerService) ScanPath(ctx context.Context, req ScanRequest) (*ScanReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	scannerPath, engine, err := DetectScanner(req.ScannerPath)
	if err != nil {
		return nil, err
	}

	absTarget, err := filepath.Abs(req.TargetPath)
	if err != nil {
		return nil, fmt.Errorf("resolve target path %q: %w", req.TargetPath, err)
	}
	info, err := os.Stat(absTarget)
	if err != nil {
		return nil, fmt.Errorf("stat target path %q: %w", absTarget, err)
	}

	var files []string
	if !info.IsDir() {
		files = []string{absTarget}
	} else {
		err = filepath.WalkDir(absTarget, func(path string, d fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				s.logger.Warn().Err(walkErr).Str("path", path).Msg("skipping unreadable path during virus scan")
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if req.RarOnly && strings.ToLower(filepath.Ext(d.Name())) != ".rar" {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("enumerate files in %q: %w", absTarget, err)
		}
	}

	start := time.Now()
	s.logger.Info().
		Str("operation", "virus_scan").
		Str("target_path", absTarget).
		Str("engine", engine).
		Int("file_count", len(files)).
		Msg("starting virus scan")

	sigVer, sigUpdated := queryDefenderSignatureStatus(ctx, engine)
	methodDesc := "Custom CLI antivirus scan"
	if engine == "defender" {
		methodDesc = "Windows Defender Custom Scan (-ScanType 3 -DisableRemediation) + SHA-256 integrity hash + non-destructive RAR entry inspection"
	} else if engine == "clamav" {
		methodDesc = "ClamAV signature scan (clamscan --no-summary) + SHA-256 integrity hash + non-destructive RAR entry inspection"
	}

	report := &ScanReport{
		TargetPath:       absTarget,
		Engine:           engine,
		EnginePath:       scannerPath,
		ScanMethod:       methodDesc,
		SignatureVersion: sigVer,
		SignatureUpdated: sigUpdated,
		ScannedAt:        time.Now().UTC(),
		TotalFiles:       len(files),
		Results:          make([]ScanFileResult, 0, len(files)),
	}

	for _, f := range files {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		res := s.scanWithEngine(ctx, f, scannerPath, engine, req.IncludeSHA256)
		report.Results = append(report.Results, res)
		switch res.Status {
		case ScanStatusClean:
			report.CleanCount++
		case ScanStatusInfected:
			report.InfectedCount++
		default:
			report.ErrorCount++
		}
	}

	report.DurationMs = time.Since(start).Milliseconds()
	s.logger.Info().
		Str("operation", "virus_scan").
		Str("target_path", absTarget).
		Int("total", report.TotalFiles).
		Int("clean", report.CleanCount).
		Int("infected", report.InfectedCount).
		Int("errors", report.ErrorCount).
		Int64("duration_ms", report.DurationMs).
		Msg("virus scan completed")

	return report, nil
}

// ScanSingleFile scans one file using the auto-detected (or configured) antivirus engine
// and returns its ScanFileResult. Used by the RAR pipeline before extracting each archive.
func (s *VirusScannerService) ScanSingleFile(ctx context.Context, filePath string, customScanner string, includeSHA256 bool) (ScanFileResult, error) {
	scannerPath, engine, err := DetectScanner(customScanner)
	if err != nil {
		return ScanFileResult{}, err
	}
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return ScanFileResult{}, fmt.Errorf("resolve file path %q: %w", filePath, err)
	}
	return s.scanWithEngine(ctx, absPath, scannerPath, engine, includeSHA256), nil
}

// scanWithEngine executes the engine CLI against absFile, maps exit codes to ScanStatus,
// optionally computes SHA-256, and logs any detected threats or errors.
func (s *VirusScannerService) scanWithEngine(ctx context.Context, absFile, scannerPath, engine string, includeSHA256 bool) ScanFileResult {
	start := time.Now()
	res := ScanFileResult{
		FilePath: absFile,
		Engine:   engine,
		Status:   ScanStatusError,
	}

	if st, err := os.Stat(absFile); err == nil {
		res.SizeBytes = st.Size()
	}

	if includeSHA256 {
		if sum, err := computeFileSHA256(absFile); err == nil {
			res.SHA256 = sum
		}
	}

	var cmd *exec.Cmd
	switch engine {
	case "defender":
		cmd = exec.CommandContext(ctx, scannerPath, "-Scan", "-ScanType", "3", "-File", absFile, "-DisableRemediation")
	case "clamav":
		cmd = exec.CommandContext(ctx, scannerPath, "--no-summary", absFile)
	default:
		cmd = exec.CommandContext(ctx, scannerPath, absFile)
	}
	res.CommandExecuted = fmt.Sprintf("%s %s", filepath.Base(scannerPath), strings.Join(cmd.Args[1:], " "))

	outBytes, err := cmd.CombinedOutput()
	res.RawOutput = strings.TrimSpace(string(outBytes))
	res.DurationMs = time.Since(start).Milliseconds()

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
			res.ThreatInfo = err.Error()
			s.logger.Error().Err(err).Str("file", absFile).Str("engine", engine).Msg("virus scanner execution failed")
			return res
		}
	}
	res.ExitCode = exitCode

	// For .rar archives, inspect inner file list without extracting to disk so the user
	// can see exactly what is inside and whether any executables/scripts are present.
	if strings.ToLower(filepath.Ext(absFile)) == ".rar" {
		total, preview, risky := inspectRarContents(ctx, absFile)
		res.ArchiveTotalEntries = total
		res.ArchiveEntries = preview
		res.RiskyFiles = risky
	}

	switch engine {
	case "defender":
		// MpCmdRun.exe exit codes: 0 = no threats found, 2 = threat detected.
		if exitCode == 0 {
			res.Status = ScanStatusClean
		} else if exitCode == 2 {
			res.Status = ScanStatusInfected
			res.ThreatInfo = "Windows Defender detected a threat"
		} else {
			res.Status = ScanStatusError
			res.ThreatInfo = fmt.Sprintf("MpCmdRun exited with code %d", exitCode)
		}
	case "clamav":
		// clamscan exit codes: 0 = clean, 1 = virus found, 2 = error.
		if exitCode == 0 {
			res.Status = ScanStatusClean
		} else if exitCode == 1 {
			res.Status = ScanStatusInfected
			res.ThreatInfo = res.RawOutput
		} else {
			res.Status = ScanStatusError
			res.ThreatInfo = fmt.Sprintf("clamscan exited with code %d", exitCode)
		}
	default:
		if exitCode == 0 {
			res.Status = ScanStatusClean
		} else {
			res.Status = ScanStatusInfected
			res.ThreatInfo = fmt.Sprintf("scanner exited with code %d", exitCode)
		}
	}

	if res.Status == ScanStatusInfected {
		s.logger.Warn().
			Str("operation", "virus_scan").
			Str("file", absFile).
			Str("engine", engine).
			Str("sha256", res.SHA256).
			Str("output", res.RawOutput).
			Msg("THREAT DETECTED in file")
	} else if res.Status == ScanStatusError {
		s.logger.Error().
			Str("operation", "virus_scan").
			Str("file", absFile).
			Str("engine", engine).
			Str("error", res.ThreatInfo).
			Msg("virus scan returned an error")
	} else {
		s.logger.Info().
			Str("operation", "virus_scan").
			Str("file", absFile).
			Str("engine", engine).
			Int64("duration_ms", res.DurationMs).
			Msg("file scanned clean")
	}

	return res
}

// computeFileSHA256 streams filePath through SHA-256 using constant memory and returns the hex digest.
func computeFileSHA256(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// queryDefenderSignatureStatus fetches the active Windows Defender virus definition
// version and last-updated timestamp so users can verify their definitions are current.
func queryDefenderSignatureStatus(ctx context.Context, engine string) (string, string) {
	if engine != "defender" {
		return "", ""
	}
	ps := `Get-MpComputerStatus | Select-Object AntivirusSignatureVersion, AntivirusSignatureLastUpdated | ConvertTo-Json -Compress`
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	out, err := cmd.Output()
	if err != nil {
		return "", ""
	}
	var parsed struct {
		AntivirusSignatureVersion     string `json:"AntivirusSignatureVersion"`
		AntivirusSignatureLastUpdated string `json:"AntivirusSignatureLastUpdated"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return "", ""
	}
	return parsed.AntivirusSignatureVersion, parsed.AntivirusSignatureLastUpdated
}

// inspectRarContents lists files inside a .rar archive using UnRAR.exe (lb) without
// writing anything to disk, returning total count, up to 50 sample entries, and any
// potentially executable/script files (.exe, .bat, .cmd, .ps1, .vbs, .scr, .msi, .dll).
func inspectRarContents(ctx context.Context, absRar string) (int, []string, []string) {
	extractorPath, kind, err := DetectExtractor("")
	if err != nil || kind != "unrar" {
		return 0, nil, nil
	}
	cmd := exec.CommandContext(ctx, extractorPath, "lb", "-p-", absRar)
	out, err := cmd.Output()
	if err != nil {
		return 0, nil, nil
	}

	riskyExts := map[string]bool{
		".exe": true, ".bat": true, ".cmd": true, ".ps1": true,
		".vbs": true, ".scr": true, ".msi": true, ".dll": true,
	}

	var entries []string
	var risky []string
	total := 0
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		total++
		if len(entries) < 50 {
			entries = append(entries, name)
		}
		ext := strings.ToLower(filepath.Ext(name))
		if riskyExts[ext] && len(risky) < 30 {
			risky = append(risky, name)
		}
	}
	return total, entries, risky
}
