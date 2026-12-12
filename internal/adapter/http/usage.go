package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Muli94/MoveYourA-BE/internal/domain/usage"
)

type usageResponse struct {
	Date      string         `json:"date"`
	Total     int            `json:"total"`
	ByOutcome map[string]int `json:"byOutcome"`
}

type usageHandler struct {
	usage UsageReporter
	now   func() time.Time
	log   *slog.Logger
}

// ServeHTTP answers GET /usage/daily?date=YYYY-MM-DD; without date, today in UTC.
func (h *usageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	day := h.now().UTC()
	if v := r.URL.Query().Get("date"); v != "" {
		parsed, err := time.Parse(time.DateOnly, v)
		if err != nil {
			writeError(w, badRequest("date must be YYYY-MM-DD"))
			return
		}
		day = parsed
	}

	summary, err := h.usage.Daily(r.Context(), day)
	if err != nil {
		apiErr := toAPIError(err)
		if apiErr == errInternal {
			h.log.ErrorContext(r.Context(), "usage summary failed", "error", err.Error())
		}
		if apiErr != nil {
			writeError(w, apiErr)
		}
		return
	}

	resp := usageResponse{Date: summary.Day.Format(time.DateOnly), Total: summary.Total, ByOutcome: make(map[string]int, len(summary.ByOutcome))}
	for _, o := range usage.Outcomes {
		resp.ByOutcome[string(o)] = summary.ByOutcome[o]
	}
	writeJSON(w, http.StatusOK, resp)
}
