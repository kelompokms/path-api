package ai

import (
	"net/http"
	"path-api/internal/utils"

	"github.com/labstack/echo/v5"
)

func requireAIUser(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		claims, err := utils.GetClaims(c)
		if err != nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "Tidak dapat mengakses data klaim")
		}
		if claims.IsAdmin() {
			return echo.NewHTTPError(http.StatusForbidden, "Admin hanya dapat memantau penggunaan AI")
		}
		return next(c)
	}
}

func (h *Handler) Routes(e *echo.Group) {
	e.GET("/ai/ops/usage", h.OpsUsage)
	group := e.Group("/ai", requireAIUser)

	group.POST("/chat", h.Chat)
	group.POST("/materi/explain", h.ExplainMateri)
	group.POST("/materi/generate", h.GenerateMateri)
	group.POST("/dokumen/ringkas", h.RingkasDokumen)
	group.POST("/koreksi", h.KoreksiTugas)
	group.POST("/similarity", h.CekKemiripan)
	group.POST("/indikasi", h.CekIndikasiAI)
}
