package handler

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/Sameer16536/go-boilerplate/internal/errs"
	"github.com/Sameer16536/go-boilerplate/internal/server"
	"github.com/Sameer16536/go-boilerplate/internal/service"
	"github.com/Sameer16536/go-boilerplate/internal/validation"
	"github.com/labstack/echo/v4"
)

// MaintenanceHandler exposes HTTP endpoints for storage analysis, installed app
// inspection, junk cleanup, antivirus scanning, quarantine/allowlist management,
// and low-storage sequential RAR extraction.
type MaintenanceHandler struct {
	Handler
	storage     *service.StorageService
	scanner     *service.VirusScannerService
	rarPipeline *service.RarPipelineService
	cleanup     *service.CleanupService
}

// NewMaintenanceHandler constructs a MaintenanceHandler wired to all maintenance services.
func NewMaintenanceHandler(s *server.Server, services *service.Services) *MaintenanceHandler {
	return &MaintenanceHandler{
		Handler:     NewHandler(s),
		storage:     services.Storage,
		scanner:     services.Scanner,
		rarPipeline: services.RarPipeline,
		cleanup:     services.Cleanup,
	}
}

// GetSystemInfo handles GET /api/v1/system/info and returns the host PC's name,
// username, OS, and mounted drives so users can verify the app is connected to their machine.
func (h *MaintenanceHandler) GetSystemInfo(c echo.Context) error {
	return c.JSON(http.StatusOK, h.storage.GetSystemInfo())
}

// AnalyzeStorage handles POST /api/v1/storage/analyze requests and returns a breakdown
// of disk usage across folders, files, extensions, and optionally installed apps.
func (h *MaintenanceHandler) AnalyzeStorage(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.AnalyzeRequest) (*service.StorageReport, error) {
			return h.storage.Analyze(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.AnalyzeRequest{},
	)(c)
}

// ListInstalledApps handles GET /api/v1/storage/apps requests and returns installed
// applications sorted descending by reported disk usage.
func (h *MaintenanceHandler) ListInstalledApps(c echo.Context) error {
	apps, err := h.storage.ListInstalledApps(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]interface{}{
		"count": len(apps),
		"apps":  apps,
	})
}

// ScanPath handles POST /api/v1/rar/scan requests to scan .rar archives or directories
// for malware using Windows Defender or ClamAV.
func (h *MaintenanceHandler) ScanPath(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.ScanRequest) (*service.ScanReport, error) {
			return h.scanner.ScanPath(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.ScanRequest{},
	)(c)
}

// DiscoverRarArchives handles POST /api/v1/rar/discover to preview all standalone and
// multi-volume .rar groups in a folder or explicit file list before extracting.
func (h *MaintenanceHandler) DiscoverRarArchives(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.DiscoverRarRequest) (*service.DiscoverRarReport, error) {
			return h.rarPipeline.Discover(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.DiscoverRarRequest{},
	)(c)
}

// ExtractRarPipeline handles POST /api/v1/rar/extract requests to sequentially scan,
// extract, verify, and delete .rar archives (and optionally merge into one combined file).
func (h *MaintenanceHandler) ExtractRarPipeline(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.ExtractRequest) (*service.ExtractReport, error) {
			return h.rarPipeline.Run(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.ExtractRequest{},
	)(c)
}

// GetMaintenanceLogs handles GET /api/v1/logs requests and returns the most recent
// structured entries from the persistent maintenance log file so the frontend UI can
// visualize backend activity without requiring terminal access.
func (h *MaintenanceHandler) GetMaintenanceLogs(c echo.Context) error {
	limit := 100
	if raw := c.QueryParam("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000 {
			return errs.NewBadRequestError("limit must be an integer between 1 and 1000", true, nil, nil, nil)
		}
		limit = parsed
	}

	logPath := ""
	if h.server.Config != nil && h.server.Config.Observability != nil {
		logPath = h.server.Config.Observability.Logging.FilePath
	}
	if logPath == "" {
		return c.JSON(http.StatusOK, map[string]interface{}{
			"log_file": "",
			"count":    0,
			"entries":  []interface{}{},
		})
	}

	f, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return c.JSON(http.StatusOK, map[string]interface{}{
				"log_file": logPath,
				"count":    0,
				"entries":  []interface{}{},
			})
		}
		return err
	}
	defer f.Close()

	// Bound memory read to the tail 4 MiB of the log file so large logs never cause OOM.
	const maxLogTailBytes int64 = 4 * 1024 * 1024
	if st, statErr := f.Stat(); statErr == nil && st.Size() > maxLogTailBytes {
		if _, seekErr := f.Seek(-maxLogTailBytes, io.SeekEnd); seekErr == nil {
			// Discard partial first line after seeking into the middle of the file.
			discard := bufio.NewReader(f)
			_, _ = discard.ReadString('\n')
		}
	}

	// Keep only a sliding ring buffer of the latest `limit` lines.
	ring := make([]string, 0, limit)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if len(ring) < limit {
			ring = append(ring, line)
		} else {
			copy(ring, ring[1:])
			ring[limit-1] = line
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	entries := make([]map[string]interface{}, 0, len(ring))
	for i := len(ring) - 1; i >= 0; i-- {
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(ring[i]), &parsed); err == nil {
			entries = append(entries, parsed)
		} else {
			entries = append(entries, map[string]interface{}{
				"message": ring[i],
				"level":   "info",
			})
		}
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"log_file": logPath,
		"count":    len(entries),
		"entries":  entries,
	})
}

// ScanJunk handles POST /api/v1/cleanup/scan requests to discover safe-to-delete
// Windows temporary, cache, and stale files.
func (h *MaintenanceHandler) ScanJunk(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.JunkScanRequest) (*service.JunkScanReport, error) {
			return h.cleanup.ScanJunk(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.JunkScanRequest{},
	)(c)
}

// DeleteJunk handles POST /api/v1/cleanup/delete requests for either one-click
// safe auto-cleanup or manual selective deletion of chosen paths.
func (h *MaintenanceHandler) DeleteJunk(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.DeleteJunkRequest) (*service.DeleteJunkReport, error) {
			return h.cleanup.DeleteJunk(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.DeleteJunkRequest{},
	)(c)
}

var sha256HexRegex = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// TrustHashRequest carries a SHA-256 hash and optional note to add to the false-positive allowlist.
type TrustHashRequest struct {
	SHA256 string `json:"sha256"`
	Note   string `json:"note"`
}

func (r *TrustHashRequest) Validate() error {
	var vErrs validation.CustomValidationErrors
	if !sha256HexRegex.MatchString(strings.TrimSpace(r.SHA256)) {
		vErrs = append(vErrs, validation.CustomValidationError{
			Field:   "sha256",
			Message: "must be a 64-character hexadecimal SHA-256 digest",
		})
	}
	if len(r.Note) > 500 {
		vErrs = append(vErrs, validation.CustomValidationError{
			Field:   "note",
			Message: "must not exceed 500 characters",
		})
	}
	if len(vErrs) > 0 {
		return vErrs
	}
	return nil
}

// RestoreQuarantineRequest carries the Defender quarantine item name to restore.
type RestoreQuarantineRequest struct {
	Name string `json:"name"`
}

func (r *RestoreQuarantineRequest) Validate() error {
	trimmed := strings.TrimSpace(r.Name)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n\x00") || strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "@") {
		return validation.CustomValidationErrors{{
			Field:   "name",
			Message: "is required and must be a valid quarantine item name",
		}}
	}
	return nil
}

// GetQuarantineAndTrusted handles GET /api/v1/rar/quarantine and returns both
// Windows Defender quarantined items and the user's false-positive SHA-256 allowlist.
func (h *MaintenanceHandler) GetQuarantineAndTrusted(c echo.Context) error {
	qReport, err := h.scanner.ListDefenderQuarantine(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]interface{}{
		"quarantine":     qReport,
		"trusted_hashes": h.scanner.ListTrustedHashes(),
	})
}

// TrustHash handles POST /api/v1/rar/trust to allowlist a false-positive SHA-256 hash.
func (h *MaintenanceHandler) TrustHash(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *TrustHashRequest) (map[string]interface{}, error) {
			if err := h.scanner.TrustHash(req.SHA256, req.Note); err != nil {
				return nil, err
			}
			return map[string]interface{}{
				"trusted":        true,
				"sha256":         req.SHA256,
				"trusted_hashes": h.scanner.ListTrustedHashes(),
			}, nil
		},
		http.StatusOK,
		&TrustHashRequest{},
	)(c)
}

// RestoreQuarantine handles POST /api/v1/rar/quarantine/restore to restore a false-positive
// file from Windows Defender quarantine.
func (h *MaintenanceHandler) RestoreQuarantine(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *RestoreQuarantineRequest) (map[string]interface{}, error) {
			out, err := h.scanner.RestoreQuarantinedFile(c.Request().Context(), req.Name)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{
				"restored": true,
				"output":   out,
			}, nil
		},
		http.StatusOK,
		&RestoreQuarantineRequest{},
	)(c)
}

// InspectArchiveEntry handles POST /api/v1/rar/inspect-entry to statically analyze
// an executable or script inside a .rar archive in memory without executing or extracting it.
func (h *MaintenanceHandler) InspectArchiveEntry(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *service.StaticInspectRequest) (*service.StaticInspectReport, error) {
			return h.scanner.InspectArchiveEntry(c.Request().Context(), *req)
		},
		http.StatusOK,
		&service.StaticInspectRequest{},
	)(c)
}

// OpenInEditorRequest carries a read-only inspection report to open in Notepad or VS Code.
type OpenInEditorRequest struct {
	Editor   string `json:"editor"`
	FileName string `json:"file_name"`
	Content  string `json:"content"`
}

func (r *OpenInEditorRequest) Validate() error {
	var vErrs validation.CustomValidationErrors
	if r.Editor != "" && !strings.EqualFold(r.Editor, "notepad") && !strings.EqualFold(r.Editor, "vscode") && !strings.EqualFold(r.Editor, "code") {
		vErrs = append(vErrs, validation.CustomValidationError{
			Field:   "editor",
			Message: "must be 'notepad' or 'vscode'",
		})
	}
	if strings.TrimSpace(r.Content) == "" || len(r.Content) > 2*1024*1024 {
		vErrs = append(vErrs, validation.CustomValidationError{
			Field:   "content",
			Message: "must be non-empty and at most 2 MiB",
		})
	}
	if len(vErrs) > 0 {
		return vErrs
	}
	return nil
}

// OpenInEditor handles POST /api/v1/rar/open-in-editor to save a safe .txt inspection
// report in logs/inspections/ and open it in Notepad or VS Code.
func (h *MaintenanceHandler) OpenInEditor(c echo.Context) error {
	return Handle(
		h.Handler,
		func(c echo.Context, req *OpenInEditorRequest) (map[string]interface{}, error) {
			savedPath, err := h.scanner.OpenReportInEditor(req.Editor, req.FileName, req.Content)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{
				"opened": true,
				"path":   savedPath,
			}, nil
		},
		http.StatusOK,
		&OpenInEditorRequest{},
	)(c)
}
