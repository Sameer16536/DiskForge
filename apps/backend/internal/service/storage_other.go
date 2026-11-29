//go:build !windows

package service

import (
	"context"
	"fmt"
)

// getDiskFreeSpace is a non-Windows fallback that returns an unsupported error
// when kernel32.dll is unavailable.
func getDiskFreeSpace(targetPath string) (*DiskVolumeInfo, error) {
	return nil, fmt.Errorf("disk volume query not implemented on this OS for %q", targetPath)
}

// listPlatformInstalledApps returns an empty slice on non-Windows platforms.
func listPlatformInstalledApps(ctx context.Context) ([]AppEntry, error) {
	return []AppEntry{}, nil
}
