package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Sameer16536/go-boilerplate/internal/config"
	"github.com/Sameer16536/go-boilerplate/internal/database"
	"github.com/Sameer16536/go-boilerplate/internal/handler"
	"github.com/Sameer16536/go-boilerplate/internal/logger"
	"github.com/Sameer16536/go-boilerplate/internal/repository"
	"github.com/Sameer16536/go-boilerplate/internal/router"
	"github.com/Sameer16536/go-boilerplate/internal/server"
	"github.com/Sameer16536/go-boilerplate/internal/service"
	"github.com/rs/zerolog"
)

const DefaultContextTimeout = 30 * time.Second

// main loads configuration and initializes the maintenance file logger, then dispatches
// to either a local CLI subcommand ("analyze", "scan", "extract") or the HTTP server ("serve").
func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	loggerService := logger.NewLoggerService(cfg.Observability)
	defer loggerService.Shutdown()

	log := logger.NewLoggerWithService(cfg.Observability, loggerService)

	subcmd := "serve"
	var args []string
	if len(os.Args) > 1 {
		subcmd = os.Args[1]
		args = os.Args[2:]
	}

	switch subcmd {
	case "analyze":
		if err := runAnalyzeCLI(args, &log); err != nil {
			log.Error().Err(err).Msg("storage analyze command failed")
			return err
		}
	case "scan":
		if err := runScanCLI(args, &log); err != nil {
			log.Error().Err(err).Msg("virus scan command failed")
			return err
		}
	case "extract":
		if err := runExtractCLI(args, &log); err != nil {
			log.Error().Err(err).Msg("rar extract command failed")
			return err
		}
	case "serve":
		if err := runHTTPServer(cfg, &log, loggerService); err != nil {
			log.Error().Err(err).Msg("http server exited with error")
			return err
		}
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", subcmd)
	}
	return nil
}

// runAnalyzeCLI executes the "analyze" subcommand to inspect disk space usage for
// folders, files, extensions, and (optionally) installed applications.
func runAnalyzeCLI(args []string, log *zerolog.Logger) error {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	rootPath := fs.String("path", ".", "Root directory or drive to analyze")
	topN := fs.Int("top", 20, "Number of top folders, files, and apps to return")
	includeApps := fs.Bool("apps", true, "Include installed applications disk usage")
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc := service.NewStorageService(log)
	report, err := svc.Analyze(context.Background(), service.AnalyzeRequest{
		RootPath:    *rootPath,
		TopN:        *topN,
		IncludeApps: *includeApps,
	})
	if err != nil {
		return err
	}
	return printJSON(report)
}

// runScanCLI executes the "scan" subcommand to scan .rar archives or directories
// for malware using Windows Defender or ClamAV.
func runScanCLI(args []string, log *zerolog.Logger) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	targetPath := fs.String("path", ".", "File or directory to scan for viruses")
	scannerPath := fs.String("scanner", "", "Optional path to MpCmdRun.exe or clamscan")
	rarOnly := fs.Bool("rar-only", true, "When scanning a directory, scan only .rar files")
	includeSHA256 := fs.Bool("sha256", true, "Compute SHA-256 hash of each scanned file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc := service.NewVirusScannerService(log)
	report, err := svc.ScanPath(context.Background(), service.ScanRequest{
		TargetPath:    *targetPath,
		ScannerPath:   *scannerPath,
		RarOnly:       *rarOnly,
		IncludeSHA256: *includeSHA256,
	})
	if err != nil {
		return err
	}
	return printJSON(report)
}

// runExtractCLI executes the "extract" subcommand to sequentially scan, extract, verify,
// and delete .rar archives (and optionally merge extracted files into one combined file).
func runExtractCLI(args []string, log *zerolog.Logger) error {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	sourceDir := fs.String("src", ".", "Directory containing .rar files")
	outputDir := fs.String("out", "./extracted", "Destination directory for extracted files")
	combineFile := fs.String("combine", "", "Optional path to merge all extracted files into one combined file")
	deleteAfter := fs.Bool("delete", true, "Delete each .rar archive immediately after verified extraction")
	scanBefore := fs.Bool("scan", true, "Scan each .rar archive for viruses before extracting")
	dryRun := fs.Bool("dry-run", false, "Preview actions without extracting or deleting files")
	unrarPath := fs.String("unrar", "", "Optional path to UnRAR.exe or 7z.exe")
	scannerPath := fs.String("scanner", "", "Optional path to MpCmdRun.exe or clamscan")
	password := fs.String("password", "", "Optional archive password")
	if err := fs.Parse(args); err != nil {
		return err
	}

	scanner := service.NewVirusScannerService(log)
	pipeline := service.NewRarPipelineService(log, scanner)
	report, err := pipeline.Run(context.Background(), service.ExtractRequest{
		SourceDir:          *sourceDir,
		OutputDir:          *outputDir,
		CombineFilePath:    *combineFile,
		DeleteAfterExtract: *deleteAfter,
		ScanBeforeExtract:  *scanBefore,
		DryRun:             *dryRun,
		UnrarPath:          *unrarPath,
		ScannerPath:        *scannerPath,
		Password:           *password,
	})
	if err != nil {
		return err
	}
	return printJSON(report)
}

// runHTTPServer starts the Echo HTTP API server and handles graceful shutdown on SIGINT/SIGTERM.
func runHTTPServer(cfg *config.Config, log *zerolog.Logger, loggerService *logger.LoggerService) error {
	if !cfg.Primary.Standalone && cfg.Primary.Env != "local" {
		migCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := database.Migrate(migCtx, log, cfg); err != nil {
			return fmt.Errorf("failed to migrate database: %w", err)
		}
	}

	srv, err := server.New(cfg, log, loggerService)
	if err != nil {
		return fmt.Errorf("failed to initialize server: %w", err)
	}

	repos := repository.NewRepositories(srv)
	services, serviceErr := service.NewServices(srv, repos)
	if serviceErr != nil {
		return fmt.Errorf("could not create services: %w", serviceErr)
	}
	handlers := handler.NewHandlers(srv, services)
	r := router.NewRouter(srv, handlers, services)
	srv.SetupHTTPServer(r)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startErrCh := make(chan error, 1)
	go func() {
		if startErr := srv.Start(); startErr != nil && !errors.Is(startErr, http.ErrServerClosed) {
			startErrCh <- startErr
		}
		close(startErrCh)
	}()

	select {
	case <-ctx.Done():
	case startErr, ok := <-startErrCh:
		if ok && startErr != nil {
			return fmt.Errorf("server failed to start: %w", startErr)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), DefaultContextTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server forced to shutdown: %w", err)
	}
	log.Info().Msg("server exited properly")
	return nil
}

// printJSON serializes v with indentation to stdout for CLI consumption.
func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// printUsage prints available CLI subcommands and flags to stderr.
func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: diskforge [serve|analyze|scan|extract] [flags]")
	fmt.Fprintln(os.Stderr, "  serve    Start the HTTP API server (default)")
	fmt.Fprintln(os.Stderr, "  analyze  Inspect disk space used by folders, files, and installed apps")
	fmt.Fprintln(os.Stderr, "  scan     Scan .rar archives or folders for viruses")
	fmt.Fprintln(os.Stderr, "  extract  Sequentially scan, extract, verify, and delete .rar archives")
}
