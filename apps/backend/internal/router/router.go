package router

import (
	"net/http"

	"github.com/Sameer16536/go-boilerplate/internal/handler"
	"github.com/Sameer16536/go-boilerplate/internal/middleware"
	"github.com/Sameer16536/go-boilerplate/internal/server"
	"github.com/Sameer16536/go-boilerplate/internal/service"
	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo {
	middlewares := middleware.NewMiddlewares(s)

	router := echo.New()
	router.IPExtractor = echo.ExtractIPDirect()

	router.HTTPErrorHandler = middlewares.Global.GlobalErrorHandler

	// global middlewares (Recover and RequestID must wrap outer layers)
	router.Use(
		middlewares.Global.Recover(),
		middleware.RequestID(),
		middlewares.Global.CORS(),
		middlewares.Global.Secure(),
		echoMiddleware.RateLimiterWithConfig(echoMiddleware.RateLimiterConfig{
			Store: echoMiddleware.NewRateLimiterMemoryStore(rate.Limit(60)),
			DenyHandler: func(c echo.Context, identifier string, err error) error {
				// Record rate limit hit metrics
				if rateLimitMiddleware := middlewares.RateLimit; rateLimitMiddleware != nil {
					rateLimitMiddleware.RecordRateLimitHit(c.Path())
				}

				s.Logger.Warn().
					Str("request_id", middleware.GetRequestID(c)).
					Str("identifier", identifier).
					Str("path", c.Path()).
					Str("method", c.Request().Method).
					Str("ip", c.RealIP()).
					Msg("rate limit exceeded")

				c.Response().Header().Set("Retry-After", "1")
				return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
			},
		}),
		middlewares.Tracing.NewRelicMiddleware(),
		middlewares.Tracing.EnhanceTracing(),
		middlewares.ContextEnhancer.EnhanceContext(),
		middlewares.Global.RequestLogger(),
	)

	// register system routes
	registerSystemRoutes(router, h)

	// register versioned routes (protected against cross-site browser requests on local PC)
	v1 := router.Group("/api/v1")
	v1.Use(middlewares.Global.LocalOriginGuard())
	v1.GET("/system/info", h.Maintenance.GetSystemInfo)
	v1.POST("/storage/analyze", h.Maintenance.AnalyzeStorage)
	v1.GET("/storage/apps", h.Maintenance.ListInstalledApps)
	v1.POST("/cleanup/scan", h.Maintenance.ScanJunk)
	v1.POST("/cleanup/delete", h.Maintenance.DeleteJunk)
	v1.POST("/rar/scan", h.Maintenance.ScanPath)
	v1.POST("/rar/discover", h.Maintenance.DiscoverRarArchives)
	v1.POST("/rar/extract", h.Maintenance.ExtractRarPipeline)
	v1.POST("/rar/inspect-entry", h.Maintenance.InspectArchiveEntry)
	v1.POST("/rar/open-in-editor", h.Maintenance.OpenInEditor)
	v1.GET("/rar/quarantine", h.Maintenance.GetQuarantineAndTrusted)
	v1.POST("/rar/trust", h.Maintenance.TrustHash)
	v1.POST("/rar/quarantine/restore", h.Maintenance.RestoreQuarantine)
	v1.GET("/logs", h.Maintenance.GetMaintenanceLogs)

	return router
}
