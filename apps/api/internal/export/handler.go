package export

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/audit"
	"github.com/Alanwei0502/takotable/apps/api/internal/menu"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

const (
	maxDuration  = 10 * time.Minute
	stallTimeout = 20 * time.Second
)

type Handler struct {
	db     database.Beginner
	images menu.Images
	logger *slog.Logger

	mu          sync.Mutex
	downloading map[uuid.UUID]bool
}

func NewHandler(db database.Beginner, images menu.Images, logger *slog.Logger) *Handler {
	return &Handler{db: db, images: images, logger: logger, downloading: map[uuid.UUID]bool{}}
}

func (h *Handler) ExportBrand(ctx context.Context, req apigen.ExportBrandRequestObject) (apigen.ExportBrandResponseObject, error) {
	var admin access.Member
	err := access.InBrand(ctx, h.db, req.Brand, func(_ pgx.Tx, m access.Member) error {
		admin = m
		return m.RequireAdmin()
	})
	if err != nil {
		return nil, err
	}
	return download{ctx: ctx, handler: h, admin: admin}, nil
}

func (h *Handler) start(brand uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.downloading[brand] {
		return false
	}
	h.downloading[brand] = true
	return true
}

func (h *Handler) finish(brand uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.downloading, brand)
}

type download struct {
	ctx     context.Context
	handler *Handler
	admin   access.Member
}

func (d download) VisitExportBrandResponse(w http.ResponseWriter) error {
	h, brand := d.handler, d.admin.BrandID
	if !h.start(brand) {
		return apierr.Conflict("export_in_progress", "another export of this brand is in progress")
	}
	defer h.finish(brand)

	err := database.InBrandEvenIfSuspended(d.ctx, h.db, brand, func(tx pgx.Tx) error {
		return audit.Record(d.ctx, tx, d.admin, audit.BrandExported, audit.Detail{})
	})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(d.ctx, maxDuration)
	defer cancel()
	out := &response{w: w, control: http.NewResponseController(w)}
	err = database.InBrandSnapshot(ctx, h.db, brand, func(tx pgx.Tx) error {
		return writeArchive(ctx, tx, out, h.images, d.admin.BrandName)
	})
	if err == nil {
		out.complete()
		return nil
	}
	if !out.started {
		return err
	}
	level := slog.LevelError
	if d.ctx.Err() != nil || errors.Is(err, errDisconnected) {
		level = slog.LevelInfo
	}
	h.logger.Log(d.ctx, level, "export interrupted", "brand_id", brand, "error", err)
	out.abort()
	return nil
}

var errDisconnected = errors.New("下載的人已經離開或太久沒有接收")

type response struct {
	w       http.ResponseWriter
	control *http.ResponseController
	started bool
}

func (r *response) Write(p []byte) (int, error) {
	if !r.started {
		r.started = true
		r.w.Header().Set("Content-Type", "application/zip")
		r.w.Header().Set("Cache-Control", "no-store")
		r.w.WriteHeader(http.StatusOK)
	}
	_ = r.control.SetWriteDeadline(time.Now().Add(stallTimeout))
	n, err := r.w.Write(p)
	if err != nil {
		return n, fmt.Errorf("%w：%w", errDisconnected, err)
	}
	return n, nil
}

func (r *response) flush() error {
	if err := r.control.Flush(); err != nil {
		return fmt.Errorf("%w：%w", errDisconnected, err)
	}
	return nil
}

func (r *response) complete() {
	_ = r.control.SetWriteDeadline(time.Time{})
}

func (r *response) abort() {
	_ = r.control.SetWriteDeadline(time.Unix(1, 0))
}
