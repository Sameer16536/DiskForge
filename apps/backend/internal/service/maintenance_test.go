package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sameer16536/go-boilerplate/internal/config"
	"github.com/Sameer16536/go-boilerplate/internal/logger"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatBytes(t *testing.T) {
	assert.Equal(t, "512 B", FormatBytes(512))
	assert.Equal(t, "1.00 KB", FormatBytes(1024))
	assert.Equal(t, "1.50 MB", FormatBytes(1572864))
	assert.Equal(t, "2.00 GB", FormatBytes(2*1024*1024*1024))
}

func TestStorageServiceAnalyze(t *testing.T) {
	tmp := t.TempDir()
	subA := filepath.Join(tmp, "folderA")
	subB := filepath.Join(tmp, "folderB")
	require.NoError(t, os.MkdirAll(subA, 0o755))
	require.NoError(t, os.MkdirAll(subB, 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(subA, "big.rar"), make([]byte, 4096), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(subB, "small.txt"), make([]byte, 512), 0o644))

	nop := zerolog.Nop()
	svc := NewStorageService(&nop)
	report, err := svc.Analyze(context.Background(), AnalyzeRequest{
		RootPath:    tmp,
		TopN:        10,
		IncludeApps: false,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(4608), report.TotalBytes)
	assert.Equal(t, int64(2), report.FileCount)
	assert.Equal(t, int64(3), report.FolderCount)
	require.NotEmpty(t, report.TopFolders)
	assert.Equal(t, tmp, report.TopFolders[0].Path)
	require.NotEmpty(t, report.TopFiles)
	assert.Equal(t, filepath.Join(subA, "big.rar"), report.TopFiles[0].Path)
	require.Len(t, report.ByExtension, 2)
	assert.Equal(t, ".rar", report.ByExtension[0].Extension)
}

func TestDiscoverRarGroups(t *testing.T) {
	tmp := t.TempDir()
	files := []string{
		"single.rar",
		"dataset.part2.rar",
		"dataset.part1.rar",
		"ignore.txt",
	}
	for _, name := range files {
		require.NoError(t, os.WriteFile(filepath.Join(tmp, name), []byte("data"), 0o644))
	}

	groups, err := discoverRarGroups(tmp)
	require.NoError(t, err)
	require.Len(t, groups, 2)

	// dataset.part1.rar comes before single.rar alphabetically
	assert.Equal(t, "dataset", groups[0].GroupName)
	assert.True(t, groups[0].IsMultiPart)
	assert.Equal(t, filepath.Join(tmp, "dataset.part1.rar"), groups[0].EntryArchive)
	assert.Len(t, groups[0].AllVolumes, 2)

	assert.Equal(t, "single.rar", groups[1].GroupName)
	assert.False(t, groups[1].IsMultiPart)
	assert.Len(t, groups[1].AllVolumes, 1)
}

func TestCombineExtractedFiles(t *testing.T) {
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "extracted")
	require.NoError(t, os.MkdirAll(outDir, 0o755))

	p1 := filepath.Join(outDir, "01.bin")
	p2 := filepath.Join(outDir, "02.bin")
	require.NoError(t, os.WriteFile(p1, []byte("HELLO-"), 0o644))
	require.NoError(t, os.WriteFile(p2, []byte("WORLD"), 0o644))

	combinedPath := filepath.Join(tmp, "combined.bin")
	nop := zerolog.Nop()
	pipeline := NewRarPipelineService(&nop, nil)

	n, err := pipeline.combineExtractedFiles(context.Background(), outDir, combinedPath, true)
	require.NoError(t, err)
	assert.Equal(t, int64(11), n)

	got, err := os.ReadFile(combinedPath)
	require.NoError(t, err)
	assert.Equal(t, "HELLO-WORLD", string(got))

	// Intermediate pieces should be deleted to save disk space
	_, err1 := os.Stat(p1)
	_, err2 := os.Stat(p2)
	assert.True(t, os.IsNotExist(err1))
	assert.True(t, os.IsNotExist(err2))
}

func TestMaintenanceLogFile(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "logs", "maintenance.log")

	obsCfg := config.DefaultObservabilityConfig()
	obsCfg.Logging.FilePath = logPath
	obsCfg.Logging.Level = "info"

	ls := logger.NewLoggerService(obsCfg)
	log := logger.NewLoggerWithService(obsCfg, ls)
	log.Info().Str("op", "test_maintenance").Msg("maintenance log entry")
	ls.Shutdown()

	data, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(data), "maintenance log entry"))
}
