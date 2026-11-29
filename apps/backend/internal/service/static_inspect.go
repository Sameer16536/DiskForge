package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxStaticInspectBytes = 25 * 1024 * 1024 // 25 MiB in-memory cap for safety

var urlRegex = regexp.MustCompile(`https?://[a-zA-Z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)

// StaticInspectRequest asks the backend to extract a single entry from a .rar archive
// into memory (never to disk, never executed) and analyze its PE imports or script text.
type StaticInspectRequest struct {
	ArchivePath string `json:"archive_path"`
	EntryPath   string `json:"entry_path"`
	Password    string `json:"password,omitempty"`
}

// Validate ensures both ArchivePath and EntryPath are provided.
func (r *StaticInspectRequest) Validate() error {
	if strings.TrimSpace(r.ArchivePath) == "" {
		return fmt.Errorf("archive_path is required")
	}
	if strings.TrimSpace(r.EntryPath) == "" {
		return fmt.Errorf("entry_path is required")
	}
	return nil
}

// CapabilityFlag describes a detected static capability (e.g. Network I/O, Process Injection)
// inferred from PE import tables or script keywords without running the file.
type CapabilityFlag struct {
	Category string `json:"category"`
	Severity string `json:"severity"` // "info", "medium", "high"
	Evidence string `json:"evidence"`
}

// StaticInspectReport summarizes what a .dll, .exe, or script inside a .rar archive
// appears to do based purely on static inspection in memory.
type StaticInspectReport struct {
	ArchivePath     string           `json:"archive_path"`
	EntryPath       string           `json:"entry_path"`
	SizeBytes       int              `json:"size_bytes"`
	SHA256          string           `json:"sha256"`
	Kind            string           `json:"kind"`       // "pe_binary", "script", "other"
	RiskLevel       string           `json:"risk_level"` // "low", "medium", "high"
	Summary         string           `json:"summary"`
	Architecture    string           `json:"architecture,omitempty"`
	IsDLL           bool             `json:"is_dll,omitempty"`
	CompileTime     string           `json:"compile_time,omitempty"`
	ImportedDLLs    []string         `json:"imported_dlls,omitempty"`
	Capabilities    []CapabilityFlag `json:"capabilities"`
	ExtractedURLs   []string         `json:"extracted_urls,omitempty"`
	ReadableStrings []string         `json:"readable_strings,omitempty"`
	ScriptPreview   string           `json:"script_preview,omitempty"`
	AIReportText    string           `json:"ai_report_text,omitempty"`
}

// InspectArchiveEntry streams a single entry from a .rar archive into memory via
// `UnRAR.exe p -inul` (zero disk writes, zero execution) and performs static PE or
// script analysis to explain what the file does.
func (s *VirusScannerService) InspectArchiveEntry(ctx context.Context, req StaticInspectRequest) (*StaticInspectReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	extractorPath, kind, err := DetectExtractor("")
	if err != nil || kind != "unrar" {
		return nil, fmt.Errorf("UnRAR.exe is required for in-memory entry inspection")
	}

	args := []string{"p", "-inul"}
	if req.Password != "" {
		args = append(args, "-p"+req.Password)
	} else {
		args = append(args, "-p-")
	}
	args = append(args, req.ArchivePath, req.EntryPath)

	cmd := exec.CommandContext(ctx, extractorPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start UnRAR pipe: %w", err)
	}

	limited := io.LimitReader(stdout, maxStaticInspectBytes+1)
	data, readErr := io.ReadAll(limited)
	_ = cmd.Wait()
	if readErr != nil {
		return nil, fmt.Errorf("read entry stream: %w", readErr)
	}
	if len(data) > maxStaticInspectBytes {
		return nil, fmt.Errorf("entry exceeds %d MB in-memory static inspection limit", maxStaticInspectBytes/(1024*1024))
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("entry %q returned 0 bytes (check entry path or archive password)", req.EntryPath)
	}

	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])

	ext := strings.ToLower(filepath.Ext(req.EntryPath))
	switch ext {
	case ".exe", ".dll", ".sys", ".scr", ".ocx":
		return analyzePEBytes(req.ArchivePath, req.EntryPath, hashHex, data), nil
	case ".bat", ".cmd", ".ps1", ".vbs", ".js", ".wsf":
		return analyzeScriptBytes(req.ArchivePath, req.EntryPath, hashHex, data), nil
	default:
		return &StaticInspectReport{
			ArchivePath:  req.ArchivePath,
			EntryPath:    req.EntryPath,
			SizeBytes:    len(data),
			SHA256:       hashHex,
			Kind:         "other",
			RiskLevel:    "low",
			Summary:      fmt.Sprintf("Non-executable %s file (%s).", ext, FormatBytes(int64(len(data)))),
			Capabilities: []CapabilityFlag{},
		}, nil
	}
}

// analyzePEBytes parses Windows PE headers, imported DLLs, Win32 API symbols, and
// embedded URLs purely in memory using Go's debug/pe package.
func analyzePEBytes(archivePath, entryPath, hashHex string, data []byte) *StaticInspectReport {
	report := &StaticInspectReport{
		ArchivePath:  archivePath,
		EntryPath:    entryPath,
		SizeBytes:    len(data),
		SHA256:       hashHex,
		Kind:         "pe_binary",
		RiskLevel:    "low",
		Capabilities: []CapabilityFlag{},
	}

	pf, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		report.Summary = "Could not parse PE header (file may be packed, corrupted, or non-PE)."
		report.RiskLevel = "medium"
		report.Capabilities = append(report.Capabilities, CapabilityFlag{
			Category: "Unparsed / Packed Binary",
			Severity: "medium",
			Evidence: err.Error(),
		})
		return report
	}
	defer pf.Close()

	switch pf.Machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		report.Architecture = "x64 (64-bit)"
	case pe.IMAGE_FILE_MACHINE_I386:
		report.Architecture = "x86 (32-bit)"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		report.Architecture = "ARM64"
	default:
		report.Architecture = fmt.Sprintf("Machine 0x%x", pf.Machine)
	}
	report.IsDLL = (pf.Characteristics & pe.IMAGE_FILE_DLL) != 0
	if pf.TimeDateStamp > 0 {
		report.CompileTime = time.Unix(int64(pf.TimeDateStamp), 0).UTC().Format("2006-01-02 15:04 UTC")
	}

	symbols, _ := pf.ImportedSymbols()
	dllSet := make(map[string]struct{})
	var highHits, medHits []string

	highAPIs := map[string]string{
		"CreateRemoteThread":        "Process injection (CreateRemoteThread)",
		"WriteProcessMemory":        "Process memory tampering (WriteProcessMemory)",
		"VirtualAllocEx":            "Remote memory allocation (VirtualAllocEx)",
		"SetWindowsHookEx":          "Input/keystroke hooking (SetWindowsHookEx)",
		"URLDownloadToFile":         "File download from URL (URLDownloadToFile)",
		"ShellExecute":              "Spawns external commands (ShellExecute)",
		"WinExec":                   "Executes external programs (WinExec)",
		"AdjustTokenPrivileges":     "Privilege escalation API (AdjustTokenPrivileges)",
	}
	medAPIs := map[string]string{
		"InternetOpen":      "HTTP/Internet access (WinINet)",
		"HttpSendRequest":   "Outbound HTTP request",
		"WSAStartup":        "Raw network sockets (Winsock)",
		"RegSetValue":       "Modifies Windows Registry",
		"RegCreateKey":      "Creates Windows Registry keys",
		"CreateProcess":     "Launches child processes",
		"CryptEncrypt":      "Encryption API (CryptEncrypt)",
		"BCryptEncrypt":     "Encryption API (BCryptEncrypt)",
	}

	for _, sym := range symbols {
		parts := strings.SplitN(sym, ":", 2)
		apiName := parts[0]
		if len(parts) == 2 {
			dllSet[parts[1]] = struct{}{}
		}
		for pattern, desc := range highAPIs {
			if strings.Contains(apiName, pattern) {
				highHits = append(highHits, desc)
			}
		}
		for pattern, desc := range medAPIs {
			if strings.Contains(apiName, pattern) {
				medHits = append(medHits, desc)
			}
		}
	}

	dlls := make([]string, 0, len(dllSet))
	for d := range dllSet {
		dlls = append(dlls, d)
	}
	sort.Strings(dlls)
	report.ImportedDLLs = dlls

	seenCap := make(map[string]bool)
	for _, h := range highHits {
		if !seenCap[h] {
			seenCap[h] = true
			report.Capabilities = append(report.Capabilities, CapabilityFlag{
				Category: "High-risk API",
				Severity: "high",
				Evidence: h,
			})
		}
	}
	for _, m := range medHits {
		if !seenCap[m] {
			seenCap[m] = true
			report.Capabilities = append(report.Capabilities, CapabilityFlag{
				Category: "System / Network API",
				Severity: "medium",
				Evidence: m,
			})
		}
	}

	urls := extractUniqueURLs(data, 15)
	report.ExtractedURLs = urls
	report.ReadableStrings = extractPrintableStrings(data, 6, 120)

	if len(highHits) > 0 {
		report.RiskLevel = "high"
		report.Summary = fmt.Sprintf("%s %s imports %d high-risk Windows API(s) such as %s.", report.Architecture, binaryKindLabel(report.IsDLL), len(highHits), highHits[0])
	} else if len(medHits) > 0 {
		report.RiskLevel = "medium"
		report.Summary = fmt.Sprintf("%s %s imports system/network APIs (%s) but no process-injection APIs.", report.Architecture, binaryKindLabel(report.IsDLL), medHits[0])
	} else {
		report.RiskLevel = "low"
		report.Summary = fmt.Sprintf("Standard %s %s importing %d system DLL(s) with no suspicious network, registry, or injection APIs detected.", report.Architecture, binaryKindLabel(report.IsDLL), len(dlls))
	}

	report.AIReportText = buildAIReportText(report)
	return report
}

// analyzeScriptBytes inspects text-based scripts (.bat, .cmd, .ps1, .vbs, .js) in memory
// for dangerous commands, encoded payloads, and embedded URLs, returning a safe preview.
func analyzeScriptBytes(archivePath, entryPath, hashHex string, data []byte) *StaticInspectReport {
	text := string(data)
	lower := strings.ToLower(text)

	report := &StaticInspectReport{
		ArchivePath:   archivePath,
		EntryPath:     entryPath,
		SizeBytes:     len(data),
		SHA256:        hashHex,
		Kind:          "script",
		RiskLevel:     "low",
		Capabilities:  []CapabilityFlag{},
		ExtractedURLs: extractUniqueURLs(data, 15),
	}

	previewLimit := 4000
	if len(text) > previewLimit {
		report.ScriptPreview = text[:previewLimit] + "\n... (truncated)"
	} else {
		report.ScriptPreview = text
	}

	patterns := []struct {
		needle   string
		severity string
		desc     string
	}{
		{"-enc", "high", "Encoded PowerShell command (-enc / -EncodedCommand)"},
		{"invoke-expression", "high", "Dynamic code execution (Invoke-Expression / iex)"},
		{"invoke-webrequest", "medium", "Downloads remote content (Invoke-WebRequest)"},
		{"certutil", "high", "Uses certutil (commonly used to download/decode payloads)"},
		{"bitsadmin", "high", "Uses bitsadmin background transfer"},
		{"disablerealtimemonitoring", "high", "Attempts to disable Windows Defender"},
		{"schtasks", "medium", "Creates scheduled task persistence"},
		{"reg add", "medium", "Modifies Windows Registry"},
		{"curl ", "medium", "Makes outbound network request (curl)"},
		{"powershell", "medium", "Invokes PowerShell"},
	}

	hasHigh := false
	hasMed := false
	for _, p := range patterns {
		if strings.Contains(lower, p.needle) {
			if p.severity == "high" {
				hasHigh = true
			} else {
				hasMed = true
			}
			report.Capabilities = append(report.Capabilities, CapabilityFlag{
				Category: "Script keyword",
				Severity: p.severity,
				Evidence: p.desc,
			})
		}
	}

	if hasHigh {
		report.RiskLevel = "high"
		report.Summary = "Script contains high-risk obfuscation, Defender-tampering, or remote-download commands. Review the preview before running."
	} else if hasMed {
		report.RiskLevel = "medium"
		report.Summary = "Script invokes system tools, registry edits, or network commands. Review the preview below."
	} else {
		report.RiskLevel = "low"
		report.Summary = "Script contains no known high-risk download, obfuscation, or Defender-tampering patterns."
	}

	report.AIReportText = buildAIReportText(report)
	return report
}

func binaryKindLabel(isDLL bool) string {
	if isDLL {
		return "DLL"
	}
	return "EXE"
}

func extractUniqueURLs(data []byte, limit int) []string {
	matches := urlRegex.FindAll(data, limit*2)
	seen := make(map[string]bool)
	var out []string
	for _, m := range matches {
		u := string(m)
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// extractPrintableStrings scans binary data for unique readable ASCII strings of at least
// minLen characters so users or an AI can inspect embedded paths, messages, and symbols.
func extractPrintableStrings(data []byte, minLen, limit int) []string {
	seen := make(map[string]bool)
	var out []string
	var cur []byte

	flush := func() {
		if len(cur) >= minLen {
			s := strings.TrimSpace(string(cur))
			if len(s) >= minLen && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
		cur = cur[:0]
	}

	for _, b := range data {
		if b >= 32 && b <= 126 {
			cur = append(cur, b)
			if len(cur) >= 240 {
				flush()
			}
		} else {
			flush()
		}
		if len(out) >= limit {
			break
		}
	}
	if len(out) < limit {
		flush()
	}
	return out
}

// buildAIReportText formats a static inspection report into a clean, paste-ready
// Markdown/text document so the user can review it in Notepad/VS Code or send it to an AI.
func buildAIReportText(r *StaticInspectReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Static Behavior Report (Zero Execution)\n")
	fmt.Fprintf(&b, "- File: %s\n", r.EntryPath)
	fmt.Fprintf(&b, "- Archive: %s\n", r.ArchivePath)
	fmt.Fprintf(&b, "- Size: %d bytes\n", r.SizeBytes)
	fmt.Fprintf(&b, "- SHA-256: %s\n", r.SHA256)
	fmt.Fprintf(&b, "- Risk Level: %s\n", strings.ToUpper(r.RiskLevel))
	fmt.Fprintf(&b, "- Summary: %s\n", r.Summary)
	if r.Architecture != "" {
		fmt.Fprintf(&b, "- Architecture: %s (DLL=%v, Compiled=%s)\n", r.Architecture, r.IsDLL, r.CompileTime)
	}
	if len(r.Capabilities) > 0 {
		fmt.Fprintf(&b, "\n## Detected Capabilities\n")
		for _, c := range r.Capabilities {
			fmt.Fprintf(&b, "- [%s] %s\n", strings.ToUpper(c.Severity), c.Evidence)
		}
	}
	if len(r.ImportedDLLs) > 0 {
		fmt.Fprintf(&b, "\n## Imported DLLs\n%s\n", strings.Join(r.ImportedDLLs, ", "))
	}
	if len(r.ExtractedURLs) > 0 {
		fmt.Fprintf(&b, "\n## Embedded URLs\n")
		for _, u := range r.ExtractedURLs {
			fmt.Fprintf(&b, "- %s\n", u)
		}
	}
	if r.ScriptPreview != "" {
		fmt.Fprintf(&b, "\n## Script Content\n```\n%s\n```\n", r.ScriptPreview)
	}
	if len(r.ReadableStrings) > 0 {
		fmt.Fprintf(&b, "\n## Readable Strings Sample (%d)\n", len(r.ReadableStrings))
		for _, s := range r.ReadableStrings {
			fmt.Fprintf(&b, "%s\n", s)
		}
	}
	return b.String()
}

// OpenReportInEditor writes content to a safe read-only .txt file inside logs/inspections/
// and opens it in Notepad or VS Code so the user can inspect or copy it without risk of execution.
func (s *VirusScannerService) OpenReportInEditor(editor, fileNameHint, content string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("report content is empty")
	}
	dir := filepath.Join("logs", "inspections")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create inspections dir: %w", err)
	}

	safeName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, filepath.Base(fileNameHint))
	if safeName == "" {
		safeName = "inspection"
	}
	outPath, err := filepath.Abs(filepath.Join(dir, safeName+".report.txt"))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write inspection file: %w", err)
	}

	bin := "notepad.exe"
	if strings.EqualFold(editor, "vscode") || strings.EqualFold(editor, "code") {
		if p, err := exec.LookPath("code"); err == nil {
			bin = p
		}
	}
	cmd := exec.Command(bin, outPath)
	if err := cmd.Start(); err != nil {
		return outPath, fmt.Errorf("failed to launch %s: %w", bin, err)
	}
	return outPath, nil
}
