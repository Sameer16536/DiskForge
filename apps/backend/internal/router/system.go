package router

import (
	"io/fs"
	"net/http"

	"github.com/Sameer16536/go-boilerplate/internal/handler"
	"github.com/Sameer16536/go-boilerplate/static"

	"github.com/labstack/echo/v4"
)

func registerSystemRoutes(r *echo.Echo, h *handler.Handlers) {
	r.GET("/status", h.Health.CheckHealth)

	staticFS := fs.FS(static.Files)
	r.GET("/static/*", echo.WrapHandler(http.StripPrefix("/static/", http.FileServer(http.FS(staticFS)))))

	r.GET("/docs", h.OpenAPI.ServeOpenAPIUI)
}
