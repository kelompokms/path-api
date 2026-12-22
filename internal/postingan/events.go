package postingan

import (
	"fmt"
	"net/http"
	"path-api/internal/db"
	"path-api/internal/utils"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

type listener struct {
	code       string
	user, task int32
	teacher    bool
	changed    chan struct{}
	classes    map[string]bool // Dashboard membership, keyed by class code with teacher flag.
}

var listeners sync.Map

// A pending refresh already covers subsequent changes. Never block a write.
func notifyClass(code string, task, student int32) {
	listeners.Range(func(key, _ any) bool {
		l := key.(*listener)
		teacher, member := l.classes[code]
		dashboard := member && (task == 0 || teacher || l.user == student)
		if dashboard || (l.code == code && (task == 0 || (l.task == task && (l.teacher || l.user == student)))) {
			select {
			case l.changed <- struct{}{}:
			default:
			}
		}
		return true
	})
}

func (h *Handler) Events(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Sesi tidak valid")
	}
	ctx := c.Request().Context()
	code := c.Param("kode_kelas")
	id, err := h.db.GetKelasID(ctx, code)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "Kelas tidak ditemukan")
	}
	member, err := h.db.IsAnggotaKelas(ctx, db.IsAnggotaKelasParams{KodeKelas: code, PenggunaID: claims.UserID})
	if err != nil || !member {
		return echo.NewHTTPError(http.StatusForbidden, "Akses kelas ditolak")
	}
	l := &listener{code: code, user: claims.UserID, changed: make(chan struct{}, 1)}
	if raw := c.QueryParam("tugas"); raw != "" {
		task, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || task <= 0 {
			return echo.NewHTTPError(http.StatusBadRequest, "ID tugas tidak valid")
		}
		l.task = int32(task)
		l.teacher, err = h.db.IsGuruKelas(ctx, db.IsGuruKelasParams{KelasID: id, PenggunaID: claims.UserID})
		if err != nil {
			return echo.NewHTTPError(http.StatusForbidden, "Akses kelas ditolak")
		}
	}
	return streamEvents(c, l)
}

// DashboardEvents uses one authenticated connection for all enrolled classes.
func (h *Handler) DashboardEvents(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Sesi tidak valid")
	}
	classes, err := h.db.ListKelas(c.Request().Context(), db.ListKelasParams{PenggunaID: claims.UserID})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal memeriksa daftar kelas")
	}
	l := &listener{user: claims.UserID, classes: make(map[string]bool), changed: make(chan struct{}, 1)}
	for _, class := range classes {
		l.classes[class.KodeKelas] = class.Guru
	}
	return streamEvents(c, l)
}

func streamEvents(c *echo.Context, l *listener) error {
	ctx := c.Request().Context()
	listeners.Store(l, true)
	defer listeners.Delete(l)
	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	// Renew authorization periodically. Only send invalidations, never records.
	renew := time.NewTimer(5 * time.Minute)
	defer renew.Stop()
	message := "data: ready"
	for {
		if _, err := fmt.Fprintf(w, "%s\n\n", message); err != nil {
			return nil
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-renew.C:
			return nil
		case <-heartbeat.C:
			message = ": keepalive"
		case <-l.changed:
			message = "data: refresh"
		}
	}
}
