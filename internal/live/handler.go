package live

import (
	"log"
	"net/http"
	"strconv"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"

	"github.com/gin-gonic/gin"
)

// defaultWindowMinutes is how far back a visitor still counts as "on the site".
// Long enough to survive someone reading a long advertorial page without firing
// an event, short enough that the globe reflects now.
const defaultWindowMinutes = 30

const maxWindowMinutes = 180

type Handler struct {
	gateway *Gateway
	repo    Repository
}

func NewHandler(gateway *Gateway, repo Repository) *Handler {
	return &Handler{gateway: gateway, repo: repo}
}

// GetSnapshot (GET /api/v1/admin/live) returns everyone currently on the site
// with their coordinates and funnel stage. Polled by the admin Live View.
func (h *Handler) GetSnapshot(c *gin.Context) {
	window := defaultWindowMinutes
	if raw := c.Query("window_minutes"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= maxWindowMinutes {
			window = n
		}
	}

	ctx := c.Request.Context()

	snap, err := h.gateway.Snapshot(ctx, window)
	if err != nil {
		// A dashboard should not 500 because an upstream analytics call failed.
		// Return an empty, explicitly-disabled snapshot so the globe renders
		// blank instead of the admin page erroring out.
		c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", &Snapshot{
			Sessions: []Session{},
			Enabled:  false,
		}))
		return
	}

	// Today's figures come from our own records, so they stand even when PostHog
	// is unavailable. A failure leaves them nil and the UI shows dashes — but log
	// it, because a silently-missing block is indistinguishable from a quiet day.
	if today, err := h.repo.Today(ctx); err != nil {
		log.Printf("live: today metrics failed: %v", err)
	} else {
		snap.Today = today
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", snap))
}
