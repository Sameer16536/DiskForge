package service

import (
	"github.com/Sameer16536/go-boilerplate/internal/lib/job"
	"github.com/Sameer16536/go-boilerplate/internal/repository"
	"github.com/Sameer16536/go-boilerplate/internal/server"
)

// Services aggregates all domain services wired into the HTTP server and CLI.
type Services struct {
	Auth        *AuthService
	Job         *job.JobService
	Storage     *StorageService
	Scanner     *VirusScannerService
	RarPipeline *RarPipelineService
	Cleanup     *CleanupService
}

// NewServices constructs all application services using the server's logger and dependencies.
func NewServices(s *server.Server, repos *repository.Repositories) (*Services, error) {
	authService := NewAuthService(s)
	storageService := NewStorageService(s.Logger)
	scannerService := NewVirusScannerService(s.Logger)
	rarPipelineService := NewRarPipelineService(s.Logger, scannerService)
	cleanupService := NewCleanupService(s.Logger)

	return &Services{
		Job:         s.Job,
		Auth:        authService,
		Storage:     storageService,
		Scanner:     scannerService,
		RarPipeline: rarPipelineService,
		Cleanup:     cleanupService,
	}, nil
}
