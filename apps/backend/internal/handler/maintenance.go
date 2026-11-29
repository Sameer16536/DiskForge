package handler

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"strconv"

	"github.com/Sameer16536/go-boilerplate/internal/server"
	"github.com/Sameer16536/go-boilerplate/internal/service"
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
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 1000 {
			limit = parsed
		}
	}

	logPath := ""
	if h.server.Config != nil && h.server.Config.Observability != nil {
		logPath = h.server.Config.Observability.Logging.FilePath
	}
	if logPath == "" {
		return c.JSON(http.StatusOK, map[string]interface{}{
			"log_file": "",
			"entries":  []interface{}{},
		})
	}

	f, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return c.JSON(http.StatusOK, map[string]interface{}{
				"log_file": logPath,
				"entries":  []interface{}{},
			})
		}
		return err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line != "" {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}

	entries := make([]map[string]interface{}, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(lines[i]), &parsed); err == nil {
			entries = append(entries, parsed)
		} else {
			entries = append(entries, map[string]interface{}{
				"message": lines[i],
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

// TrustHashRequest carries a SHA-256 hash and optional note to add to the false-positive allowlist.
type TrustHashRequest struct {
	SHA256 string `json:"sha256"`
	Note   string `json:"note"`
}

func (r *TrustHashRequest) Validate() error { return nil }

// RestoreQuarantineRequest carries the Defender quarantine item name to restore.
type RestoreQuarantineRequest struct {
	Name string `json:"name"`
}

func (r *RestoreQuarantineRequest) Validate() error { return nil }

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

func (r *OpenInEditorRequest) Validate() error { return nil }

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
