package service

import (
	"container/heap"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// StorageService inspects disk volumes, folder/file space usage, and installed applications
// to help identify what is consuming storage on the machine.
type StorageService struct {
	logger *zerolog.Logger
}

// NewStorageService constructs a StorageService bound to the provided maintenance logger.
func NewStorageService(logger *zerolog.Logger) *StorageService {
	if logger == nil {
		nop := zerolog.Nop()
		logger = &nop
	}
	return &StorageService{logger: logger}
}

// AnalyzeRequest defines parameters for scanning a directory tree and installed applications.
type AnalyzeRequest struct {
	RootPath    string `json:"root_path" query:"root_path"`
	TopN        int    `json:"top_n" query:"top_n"`
	IncludeApps bool   `json:"include_apps" query:"include_apps"`
}

// Validate normalizes defaults on AnalyzeRequest and verifies that RootPath is non-empty.
// Implements validation.Validatable for Echo handler binding.
func (r *AnalyzeRequest) Validate() error {
	if strings.TrimSpace(r.RootPath) == "" {
		r.RootPath = "."
	}
	if r.TopN <= 0 {
		r.TopN = 20
	}
	if r.TopN > 500 {
		r.TopN = 500
	}
	return nil
}

// DiskVolumeInfo summarizes total, free, and used capacity for a filesystem volume.
type DiskVolumeInfo struct {
	Path        string  `json:"path"`
	TotalBytes  int64   `json:"total_bytes"`
	FreeBytes   int64   `json:"free_bytes"`
	UsedBytes   int64   `json:"used_bytes"`
	TotalHuman  string  `json:"total_human"`
	FreeHuman   string  `json:"free_human"`
	UsedHuman   string  `json:"used_human"`
	UsedPercent float64 `json:"used_percent"`
}

// FolderEntry describes cumulative disk usage and file count for a directory.
type FolderEntry struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	SizeHuman string `json:"size_human"`
	FileCount int64  `json:"file_count"`
}

// FileEntry describes a single file's size, extension, and modification timestamp.
type FileEntry struct {
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	SizeHuman string    `json:"size_human"`
	Extension string    `json:"extension"`
	ModTime   time.Time `json:"mod_time"`
}

// ExtensionStat aggregates count and total bytes for a file extension (e.g. ".rar").
type ExtensionStat struct {
	Extension  string `json:"extension"`
	FileCount  int64  `json:"file_count"`
	TotalBytes int64  `json:"total_bytes"`
	SizeHuman  string `json:"size_human"`
}

// AppEntry describes an installed application and its reported disk footprint.
type AppEntry struct {
	Name            string `json:"name"`
	Version         string `json:"version,omitempty"`
	Publisher       string `json:"publisher,omitempty"`
	InstallLocation string `json:"install_location,omitempty"`
	SizeBytes       int64  `json:"size_bytes"`
	SizeHuman       string `json:"size_human"`
	Source          string `json:"source"`
}

// StorageReport is the complete output of a storage analysis run.
type StorageReport struct {
	RootPath      string          `json:"root_path"`
	ScannedAt     time.Time       `json:"scanned_at"`
	DurationMs    int64           `json:"duration_ms"`
	TotalBytes    int64           `json:"total_bytes"`
	TotalHuman    string          `json:"total_human"`
	FileCount     int64           `json:"file_count"`
	FolderCount   int64           `json:"folder_count"`
	SkippedErrors int64           `json:"skipped_errors"`
	DiskInfo      *DiskVolumeInfo `json:"disk_info,omitempty"`
	TopFolders    []FolderEntry   `json:"top_folders"`
	TopFiles      []FileEntry     `json:"top_files"`
	ByExtension   []ExtensionStat `json:"by_extension"`
	InstalledApps []AppEntry      `json:"installed_apps,omitempty"`
}

// Analyze walks req.RootPath, aggregates folder/file/extension sizes, optionally queries
// installed applications, and logs a summary to the maintenance log.
// Inaccessible subdirectories are skipped and counted in SkippedErrors rather than aborting.
func (s *StorageService) Analyze(ctx context.Context, req AnalyzeRequest) (*StorageReport, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	absRoot, err := filepath.Abs(req.RootPath)
	if err != nil {
		return nil, fmt.Errorf("resolve root path %q: %w", req.RootPath, err)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, fmt.Errorf("stat root path %q: %w", absRoot, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("root path %q is not a directory", absRoot)
	}

	start := time.Now()
	s.logger.Info().
		Str("operation", "storage_analyze").
		Str("root_path", absRoot).
		Int("top_n", req.TopN).
		Bool("include_apps", req.IncludeApps).
		Msg("starting storage space analysis")

	diskInfo, diskErr := getDiskFreeSpace(absRoot)
	if diskErr != nil {
		s.logger.Warn().Err(diskErr).Str("root_path", absRoot).Msg("could not query volume disk space")
	}

	walkRes, err := s.walkDirectory(ctx, absRoot, req.TopN)
	if err != nil {
		return nil, err
	}

	var apps []AppEntry
	if req.IncludeApps {
		apps, err = s.ListInstalledApps(ctx)
		if err != nil {
			s.logger.Warn().Err(err).Msg("failed to enumerate installed applications")
		} else if len(apps) > req.TopN {
			apps = apps[:req.TopN]
		}
	}

	report := &StorageReport{
		RootPath:      absRoot,
		ScannedAt:     time.Now().UTC(),
		DurationMs:    time.Since(start).Milliseconds(),
		TotalBytes:    walkRes.totalBytes,
		TotalHuman:    FormatBytes(walkRes.totalBytes),
		FileCount:     walkRes.fileCount,
		FolderCount:   walkRes.folderCount,
		SkippedErrors: walkRes.skippedErrors,
		DiskInfo:      diskInfo,
		TopFolders:    walkRes.topFolders,
		TopFiles:      walkRes.topFiles,
		ByExtension:   walkRes.byExtension,
		InstalledApps: apps,
	}

	s.logger.Info().
		Str("operation", "storage_analyze").
		Str("root_path", absRoot).
		Int64("total_bytes", report.TotalBytes).
		Str("total_human", report.TotalHuman).
		Int64("files", report.FileCount).
		Int64("folders", report.FolderCount).
		Int64("skipped_errors", report.SkippedErrors).
		Int64("duration_ms", report.DurationMs).
		Msg("storage space analysis completed")

	return report, nil
}

// GetDiskUsage returns total, free, and used space for the volume containing targetPath.
func (s *StorageService) GetDiskUsage(targetPath string) (*DiskVolumeInfo, error) {
	return getDiskFreeSpace(targetPath)
}

// ListInstalledApps returns installed applications sorted descending by reported disk usage.
func (s *StorageService) ListInstalledApps(ctx context.Context) ([]AppEntry, error) {
	s.logger.Info().Str("operation", "list_installed_apps").Msg("enumerating installed applications")
	apps, err := listPlatformInstalledApps(ctx)
	if err != nil {
		return nil, err
	}
	s.logger.Info().
		Str("operation", "list_installed_apps").
		Int("app_count", len(apps)).
		Msg("installed applications enumerated")
	return apps, nil
}

type walkAggregation struct {
	totalBytes    int64
	fileCount     int64
	folderCount   int64
	skippedErrors int64
	topFolders    []FolderEntry
	topFiles      []FileEntry
	byExtension   []ExtensionStat
}

// fileMinHeap maintains the top N largest files in O(N log TopN) time and O(TopN) memory
// so scanning drives with 1M+ files does not allocate millions of FileEntry structs.
type fileMinHeap []FileEntry

func (h fileMinHeap) Len() int           { return len(h) }
func (h fileMinHeap) Less(i, j int) bool { return h[i].SizeBytes < h[j].SizeBytes }
func (h fileMinHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileMinHeap) Push(x any)        { *h = append(*h, x.(FileEntry)) }
func (h *fileMinHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// SystemInfo identifies the host machine and its mounted storage drives so users
// can verify the dashboard is connected to their specific PC.
type SystemInfo struct {
	Hostname string           `json:"hostname"`
	Username string           `json:"username"`
	OS       string           `json:"os"`
	Arch     string           `json:"arch"`
	NumCPU   int              `json:"num_cpu"`
	Drives   []DiskVolumeInfo `json:"drives"`
}

// GetSystemInfo returns the local hostname, active OS username, platform, and drive capacities.
func (s *StorageService) GetSystemInfo() *SystemInfo {
	hostname, _ := os.Hostname()
	username := os.Getenv("USERNAME")
	if username == "" {
		username = os.Getenv("USER")
	}

	var drives []DiskVolumeInfo
	if runtime.GOOS == "windows" {
		for letter := 'C'; letter <= 'Z'; letter++ {
			drivePath := fmt.Sprintf("%c:\\", letter)
			if info, err := getDiskFreeSpace(drivePath); err == nil && info.TotalBytes > 0 {
				drives = append(drives, *info)
			}
		}
	} else {
		if info, err := getDiskFreeSpace("/"); err == nil {
			drives = append(drives, *info)
		}
	}

	return &SystemInfo{
		Hostname: hostname,
		Username: username,
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		NumCPU:   runtime.NumCPU(),
		Drives:   drives,
	}
}

// walkDirectory recursively traverses absRoot, accumulates folder sizes bottom-up in O(folders),
// tracks largest files using a bounded min-heap of size topN, and returns topN items.
// Respects ctx cancellation and skips unreadable entries while logging them.
func (s *StorageService) walkDirectory(ctx context.Context, absRoot string, topN int) (*walkAggregation, error) {
	type folderAcc struct {
		size  int64
		files int64
	}
	folderMap := make(map[string]*folderAcc, 4096)
	extMap := make(map[string]*ExtensionStat, 64)
	topFilesHeap := &fileMinHeap{}
	heap.Init(topFilesHeap)

	var totalBytes, fileCount, folderCount, skippedErrors int64

	err := filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			skippedErrors++
			s.logger.Debug().Err(walkErr).Str("path", path).Msg("skipping inaccessible path during storage scan")
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			folderCount++
			if _, ok := folderMap[path]; !ok {
				folderMap[path] = &folderAcc{}
			}
			return nil
		}

		info, err := d.Info()
		if err != nil {
			skippedErrors++
			return nil
		}

		size := info.Size()
		totalBytes += size
		fileCount++

		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == "" {
			ext = "(no_ext)"
		}
		es, ok := extMap[ext]
		if !ok {
			es = &ExtensionStat{Extension: ext}
			extMap[ext] = es
		}
		es.FileCount++
		es.TotalBytes += size

		// Maintain bounded min-heap of size topN for O(topN) memory usage.
		if topN > 0 {
			if topFilesHeap.Len() < topN {
				heap.Push(topFilesHeap, FileEntry{
					Path:      path,
					SizeBytes: size,
					Extension: ext,
					ModTime:   info.ModTime().UTC(),
				})
			} else if size > (*topFilesHeap)[0].SizeBytes {
				(*topFilesHeap)[0] = FileEntry{
					Path:      path,
					SizeBytes: size,
					Extension: ext,
					ModTime:   info.ModTime().UTC(),
				}
				heap.Fix(topFilesHeap, 0)
			}
		}

		// Accumulate direct file size into immediate parent directory; rolled up bottom-up below.
		parent := filepath.Dir(path)
		acc, exists := folderMap[parent]
		if !exists {
			acc = &folderAcc{}
			folderMap[parent] = acc
		}
		acc.size += size
		acc.files++

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk directory %q: %w", absRoot, err)
	}

	// Roll up folder totals from deepest directories to absRoot in O(folders log folders).
	dirPaths := make([]string, 0, len(folderMap))
	for p := range folderMap {
		dirPaths = append(dirPaths, p)
	}
	sort.Slice(dirPaths, func(i, j int) bool {
		return len(dirPaths[i]) > len(dirPaths[j])
	})
	for _, p := range dirPaths {
		if p == absRoot {
			continue
		}
		parent := filepath.Dir(p)
		if parent == p {
			continue
		}
		if pAcc, ok := folderMap[parent]; ok {
			acc := folderMap[p]
			pAcc.size += acc.size
			pAcc.files += acc.files
		}
	}

	folders := make([]FolderEntry, 0, len(folderMap))
	for p, acc := range folderMap {
		folders = append(folders, FolderEntry{
			Path:      p,
			SizeBytes: acc.size,
			SizeHuman: FormatBytes(acc.size),
			FileCount: acc.files,
		})
	}
	sort.Slice(folders, func(i, j int) bool {
		return folders[i].SizeBytes > folders[j].SizeBytes
	})
	if topN >= 0 && len(folders) > topN {
		folders = folders[:topN]
	}

	topFiles := make([]FileEntry, topFilesHeap.Len())
	copy(topFiles, *topFilesHeap)
	sort.Slice(topFiles, func(i, j int) bool {
		return topFiles[i].SizeBytes > topFiles[j].SizeBytes
	})
	for i := range topFiles {
		topFiles[i].SizeHuman = FormatBytes(topFiles[i].SizeBytes)
	}

	exts := make([]ExtensionStat, 0, len(extMap))
	for _, es := range extMap {
		es.SizeHuman = FormatBytes(es.TotalBytes)
		exts = append(exts, *es)
	}
	sort.Slice(exts, func(i, j int) bool {
		return exts[i].TotalBytes > exts[j].TotalBytes
	})
	if topN >= 0 && len(exts) > topN {
		exts = exts[:topN]
	}

	return &walkAggregation{
		totalBytes:    totalBytes,
		fileCount:     fileCount,
		folderCount:   folderCount,
		skippedErrors: skippedErrors,
		topFolders:    folders,
		topFiles:      topFiles,
		byExtension:   exts,
	}, nil
}

// FormatBytes formats a byte count into a human-readable IEC string (e.g. "1.50 GB").
func FormatBytes(bytes int64) string {
	if bytes <= 0 {
		return "0 B"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	suffixes := []string{"KB", "MB", "GB", "TB", "PB", "EB"}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit && exp < len(suffixes)-1; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %s", float64(bytes)/float64(div), suffixes[exp])
}
