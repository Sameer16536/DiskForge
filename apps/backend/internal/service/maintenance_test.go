package service

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Sameer16536/diskforge/internal/config"
	"github.com/Sameer16536/diskforge/internal/logger"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatBytes(t *testing.T) {
	assert.Equal(t, "0 B", FormatBytes(0))
	assert.Equal(t, "0 B", FormatBytes(-10))
	assert.Equal(t, "512 B", FormatBytes(512))
	assert.Equal(t, "1.00 KB", FormatBytes(1024))
	assert.Equal(t, "1.50 MB", FormatBytes(1572864))
	assert.Equal(t, "2.00 GB", FormatBytes(2*1024*1024*1024))
	assert.Equal(t, "1.00 EB", FormatBytes(1<<60))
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

	// Guard against topN <= 0 panic in walkDirectory
	walkZero, err := svc.walkDirectory(context.Background(), tmp, 0)
	require.NoError(t, err)
	assert.Empty(t, walkZero.topFiles)
}

func TestDiscoverRarGroupsNumericOrdering(t *testing.T) {
	tmp := t.TempDir()
	files := []string{
		"single.rar",
		"dataset.part10.rar",
		"dataset.part02.rar",
		"dataset.part1.rar",
		"ignore.txt",
	}
	for _, name := range files {
		require.NoError(t, os.WriteFile(filepath.Join(tmp, name), []byte("data"), 0o644))
	}

	groups, err := discoverRarGroups(tmp)
	require.NoError(t, err)
	require.Len(t, groups, 2)

	assert.Equal(t, "dataset", groups[0].GroupName)
	assert.True(t, groups[0].IsMultiPart)
	assert.Equal(t, filepath.Join(tmp, "dataset.part1.rar"), groups[0].EntryArchive)
	require.Len(t, groups[0].AllVolumes, 3)
	assert.Equal(t, filepath.Join(tmp, "dataset.part02.rar"), groups[0].AllVolumes[1])
	assert.Equal(t, filepath.Join(tmp, "dataset.part10.rar"), groups[0].AllVolumes[2])
	assert.Empty(t, groups[0].Warning)

	assert.Equal(t, "single.rar", groups[1].GroupName)
	assert.False(t, groups[1].IsMultiPart)
	assert.Len(t, groups[1].AllVolumes, 1)
}

func TestDiscoverRarGroupsFromMultiplePaths(t *testing.T) {
	tmp := t.TempDir()
	dirA := filepath.Join(tmp, "dirA")
	dirB := filepath.Join(tmp, "dirB")
	require.NoError(t, os.MkdirAll(dirA, 0o755))
	require.NoError(t, os.MkdirAll(dirB, 0o755))

	f1 := filepath.Join(dirA, "archive.part2.rar")
	f2 := filepath.Join(dirB, "archive.part1.rar")
	require.NoError(t, os.WriteFile(f1, []byte("a"), 0o644))
	require.NoError(t, os.WriteFile(f2, []byte("b"), 0o644))

	// Same filename in different folders must stay separate groups
	groups, err := discoverRarGroupsFromPaths([]string{f1, f2})
	require.NoError(t, err)
	require.Len(t, groups, 2)
	assert.Contains(t, groups[0].Warning, "missing part 1")
}

func TestExtractRequestValidateDistinctOutput(t *testing.T) {
	tmp := t.TempDir()
	req := ExtractRequest{
		SourceDir:       tmp,
		OutputDir:       strings.ToUpper(tmp),
		CombineFilePath: filepath.Join(tmp, "combined.bin"),
	}
	err := req.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "distinct")
}

func TestCombineExtractedFiles(t *testing.T) {
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "extracted")
	require.NoError(t, os.MkdirAll(outDir, 0o755))

	p1 := filepath.Join(outDir, "01.bin")
	p2 := filepath.Join(outDir, "02.bin")
	require.NoError(t, os.WriteFile(p1, []byte("HELLO-"), 0o644))
	require.NoError(t, os.WriteFile(p2, []byte("WORLD"), 0o644))

	combinedPath := filepath.Join(outDir, "Combined.bin")
	nop := zerolog.Nop()
	pipeline := NewRarPipelineService(&nop, nil)

	n, err := pipeline.combineExtractedFiles(context.Background(), outDir, combinedPath, true)
	require.NoError(t, err)
	assert.Equal(t, int64(11), n)

	got, err := os.ReadFile(combinedPath)
	require.NoError(t, err)
	assert.Equal(t, "HELLO-WORLD", string(got))

	// Intermediate pieces should be deleted to save disk space, while combinedPath survives
	_, err1 := os.Stat(p1)
	_, err2 := os.Stat(p2)
	assert.True(t, os.IsNotExist(err1))
	assert.True(t, os.IsNotExist(err2))
}

func TestCleanupProtectedPathsAndValidation(t *testing.T) {
	assert.True(t, isProtectedSystemRoot(`C:\`))
	assert.True(t, isProtectedSystemRoot(`C:\Windows\System32\drivers`))
	assert.True(t, isProtectedSystemRoot(`C:\Program Files\Git`))
	assert.True(t, isProtectedSystemRoot(`C:\Users`))
	assert.False(t, isProtectedSystemRoot(`C:\Windows\Temp`))

	_, err := validateCleanTarget(`\\evil\share\folder`)
	require.Error(t, err)
}

func TestTrustHashValidationAndConcurrency(t *testing.T) {
	tmp := t.TempDir()
	nop := zerolog.Nop()
	svc := &VirusScannerService{
		logger:        &nop,
		trustFilePath: filepath.Join(tmp, "trusted.json"),
		trusted:       make(map[string]TrustedHashEntry),
	}

	require.Error(t, svc.TrustHash("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", "not hex"))

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			h := strings.Repeat(string(rune('a'+idx)), 64)
			assert.NoError(t, svc.TrustHash(h, "concurrent"))
		}(i)
	}
	wg.Wait()
	assert.Len(t, svc.ListTrustedHashes(), 6)
}

func TestAnalyzeScriptBytesUTF8AndEncRegex(t *testing.T) {
	// Ensure "utf-8-encoding" does not trigger "-enc" false positive, and UTF-8 slicing is valid
	script := "# utf-8-encoding\n" + strings.Repeat("é", 2500)
	rep := analyzeScriptBytes("a.rar", "test.ps1", "abc", []byte(script))
	assert.Equal(t, "low", rep.RiskLevel)
	assert.Empty(t, rep.Capabilities)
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
	assert.False(t, strings.Contains(string(data), "\x1b["), "log file must contain pure JSON lines, not ANSI escape codes")
}

func TestRollingVolumeDeleteWithRealUnRAR(t *testing.T) {
	rarExe := `C:\Program Files\WinRAR\Rar.exe`
	unrarExe := `C:\Program Files\WinRAR\UnRAR.exe`
	if _, err := os.Stat(rarExe); err != nil {
		t.Skip("Rar.exe not installed")
	}
	if _, err := os.Stat(unrarExe); err != nil {
		t.Skip("UnRAR.exe not installed")
	}

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	outDir := filepath.Join(tmp, "out")
	require.NoError(t, os.MkdirAll(srcDir, 0o755))

	payload := make([]byte, 3*1024*1024)
	_, err := rand.Read(payload)
	require.NoError(t, err)
	origFile := filepath.Join(srcDir, "payload.bin")
	require.NoError(t, os.WriteFile(origFile, payload, 0o644))

	cmd := exec.Command(rarExe, "a", "-v1024k", "-ep1", filepath.Join(srcDir, "dataset.rar"), origFile)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.NoError(t, os.Remove(origFile))

	nop := zerolog.Nop()
	pipeline := NewRarPipelineService(&nop, nil)
	report, err := pipeline.Run(context.Background(), ExtractRequest{
		SourceDir:           srcDir,
		OutputDir:           outDir,
		DeleteAfterExtract:  true,
		RollingVolumeDelete: true,
		ScanBeforeExtract:   false,
		UnrarPath:           unrarExe,
	})
	require.NoError(t, err)
	require.Equal(t, 1, report.ExtractedGroups)
	require.Equal(t, 1, report.DeletedGroups)
	require.Greater(t, report.TotalFreedBytes, int64(3*1024*1024))

	extracted, err := os.ReadFile(filepath.Join(outDir, "payload.bin"))
	require.NoError(t, err)
	assert.Equal(t, payload, extracted)

	remaining, err := os.ReadDir(srcDir)
	require.NoError(t, err)
	assert.Empty(t, remaining)
}
