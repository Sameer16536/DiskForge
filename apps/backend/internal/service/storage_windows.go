//go:build windows

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32DLL             = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceExW = kernel32DLL.NewProc("GetDiskFreeSpaceExW")
)

// getDiskFreeSpace queries the Windows kernel32 GetDiskFreeSpaceExW API for the drive
// containing targetPath and returns total, free, and used byte counts.
// Fails if targetPath is invalid or the drive is inaccessible.
func getDiskFreeSpace(targetPath string) (*DiskVolumeInfo, error) {
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return nil, fmt.Errorf("resolve path %q: %w", targetPath, err)
	}
	vol := filepath.VolumeName(absPath)
	if vol == "" {
		vol = absPath
	} else {
		vol += `\`
	}

	ptr, err := syscall.UTF16PtrFromString(vol)
	if err != nil {
		return nil, fmt.Errorf("encode volume path %q: %w", vol, err)
	}

	var freeBytesAvailable, totalNumberOfBytes, totalNumberOfFreeBytes uint64
	ret, _, callErr := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalNumberOfBytes)),
		uintptr(unsafe.Pointer(&totalNumberOfFreeBytes)),
	)
	if ret == 0 {
		return nil, fmt.Errorf("GetDiskFreeSpaceExW(%s) failed: %w", vol, callErr)
	}

	total := int64(totalNumberOfBytes)
	free := int64(freeBytesAvailable)
	used := total - free
	pct := 0.0
	if total > 0 {
		pct = float64(used) / float64(total) * 100.0
	}

	return &DiskVolumeInfo{
		Path:        vol,
		TotalBytes:  total,
		FreeBytes:   free,
		UsedBytes:   used,
		TotalHuman:  FormatBytes(total),
		FreeHuman:   FormatBytes(free),
		UsedHuman:   FormatBytes(used),
		UsedPercent: pct,
	}, nil
}

// registryAppRaw represents the JSON fields returned by PowerShell when querying
// Windows Uninstall registry keys for installed applications.
type registryAppRaw struct {
	DisplayName     string `json:"DisplayName"`
	DisplayVersion  string `json:"DisplayVersion"`
	Publisher       string `json:"Publisher"`
	InstallLocation string `json:"InstallLocation"`
	EstimatedSizeKB int64  `json:"EstimatedSize"`
}

// listPlatformInstalledApps enumerates installed Windows applications and their reported sizes
// from 64-bit, 32-bit (WOW6432Node), and per-user Uninstall registry hives via PowerShell.
// Applications are deduplicated by lowercase name and sorted descending by size.
func listPlatformInstalledApps(ctx context.Context) ([]AppEntry, error) {
	psScript := `$paths = @(
  'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*'
)
$items = Get-ItemProperty $paths -ErrorAction SilentlyContinue |
  Where-Object { $_.DisplayName -and $_.DisplayName.Trim() -ne '' } |
  Select-Object DisplayName, DisplayVersion, Publisher, InstallLocation, EstimatedSize
$items | ConvertTo-Json -Compress`

	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("query installed apps via PowerShell: %w", err)
	}

	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" || trimmed == "null" {
		return []AppEntry{}, nil
	}

	var rawList []registryAppRaw
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rawList); err != nil {
			return nil, fmt.Errorf("parse installed apps JSON array: %w", err)
		}
	} else {
		var single registryAppRaw
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, fmt.Errorf("parse installed app JSON object: %w", err)
		}
		rawList = []registryAppRaw{single}
	}

	seen := make(map[string]AppEntry, len(rawList))
	for _, r := range rawList {
		name := strings.TrimSpace(r.DisplayName)
		if name == "" {
			continue
		}
		sizeBytes := r.EstimatedSizeKB * 1024
		key := strings.ToLower(name)
		if existing, exists := seen[key]; exists && existing.SizeBytes >= sizeBytes {
			continue
		}
		seen[key] = AppEntry{
			Name:            name,
			Version:         strings.TrimSpace(r.DisplayVersion),
			Publisher:       strings.TrimSpace(r.Publisher),
			InstallLocation: strings.TrimSpace(r.InstallLocation),
			SizeBytes:       sizeBytes,
			SizeHuman:       FormatBytes(sizeBytes),
			Source:          "windows_registry",
		}
	}

	apps := make([]AppEntry, 0, len(seen))
	for _, app := range seen {
		apps = append(apps, app)
	}
	sort.Slice(apps, func(i, j int) bool {
		if apps[i].SizeBytes == apps[j].SizeBytes {
			return apps[i].Name < apps[j].Name
		}
		return apps[i].SizeBytes > apps[j].SizeBytes
	})

	return apps, nil
}
