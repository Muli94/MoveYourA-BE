package http

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
)

// RankingReader reads a month's ranking; *ranking.Service implements it.
type RankingReader interface {
	Monthly(ctx context.Context, q ranking.Query) (ranking.Board, error)
}

// anonymousMaxAge is how long a shared cache may keep the anonymous answer, which is the same for everyone.
const anonymousMaxAge = 60

type rankingEntryDTO struct {
	WalkerID        string `json:"walkerId"`
	DisplayName     string `json:"displayName"`
	Place           int    `json:"place"`
	DistanceMeters  int    `json:"distanceMeters"`
	IsCurrentWalker bool   `json:"isCurrentWalker"`
}

type rankingResponse struct {
	Month              string            `json:"month"`
	RankedCount        int               `json:"rankedCount"`
	Entries            []rankingEntryDTO `json:"entries"`
	CurrentWalkerEntry *rankingEntryDTO  `json:"currentWalkerEntry"`
	NextCursor         *string           `json:"nextCursor"`
	Viewer             string            `json:"viewer"`
}

type rankingsHandler struct {
	rankings RankingReader
	now      func() time.Time
	log      *slog.Logger
}

// ServeHTTP answers GET /rankings/monthly?month=YYYY-MM&limit=N&cursor=C. It is public: optionalUser ran before it.
func (h *rankingsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var caller *account.User
	if u, ok := userFrom(r.Context()); ok {
		caller = &u
	}
	q, apiErr := h.decodeQuery(r)
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}
	q.Caller = caller
	board, err := h.rankings.Monthly(r.Context(), q)
	if err != nil {
		respondError(w, r, h.log, "ranking failed", err)
		return
	}
	// The default month depends on the time zone, and the caller's state on the token.
	w.Header().Set("Vary", "Authorization, "+timeZoneHeader)
	if board.Viewer == ranking.ViewerAnonymous {
		w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(anonymousMaxAge))
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	writeJSON(w, http.StatusOK, toRankingResponse(board, caller))
}

func (h *rankingsHandler) decodeQuery(r *http.Request) (ranking.Query, *apiError) {
	params := r.URL.Query()
	q := ranking.Query{Limit: ranking.DefaultPageSize}

	if v := params.Get("month"); v != "" {
		month, err := time.Parse(monthLayout, v)
		if err != nil {
			return ranking.Query{}, badRequest("month must be YYYY-MM")
		}
		q.Month = month
	} else {
		loc, apiErr := requestLocation(r)
		if apiErr != nil {
			return ranking.Query{}, apiErr
		}
		q.Month = walk.StartOfMonth(walk.LocalDate(h.now(), loc))
	}
	if v := params.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > ranking.MaxPageSize {
			return ranking.Query{}, badRequest("limit must be a whole number in [1, " + strconv.Itoa(ranking.MaxPageSize) + "]")
		}
		q.Limit = n
	}
	if v := params.Get("cursor"); v != "" {
		offset, ok := decodeCursor(v)
		if !ok {
			return ranking.Query{}, badRequest("cursor is not one this server gave")
		}
		q.Offset = offset
	}
	return q, nil
}

// A cursor is opaque to the app; today it is the offset of the next page.
func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o" + strconv.Itoa(offset)))
}

func decodeCursor(c string) (int, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || len(raw) < 2 || raw[0] != 'o' {
		return 0, false
	}
	n, err := strconv.Atoi(string(raw[1:]))
	return n, err == nil && n > 0
}

func toRankingResponse(b ranking.Board, caller *account.User) rankingResponse {
	resp := rankingResponse{
		Month:       b.Month.Format(monthLayout),
		RankedCount: b.RankedCount,
		Entries:     make([]rankingEntryDTO, len(b.Entries)),
		Viewer:      string(b.Viewer),
	}
	for i, e := range b.Entries {
		resp.Entries[i] = toRankingEntry(e, caller)
	}
	if b.Current != nil {
		own := toRankingEntry(*b.Current, caller)
		resp.CurrentWalkerEntry = &own
	}
	if b.NextOffset > 0 {
		next := encodeCursor(b.NextOffset)
		resp.NextCursor = &next
	}
	return resp
}

func toRankingEntry(e ranking.Entry, caller *account.User) rankingEntryDTO {
	return rankingEntryDTO{
		WalkerID:        e.UserID.String(),
		DisplayName:     e.DisplayName,
		Place:           e.Place,
		DistanceMeters:  e.DistanceMeters,
		IsCurrentWalker: caller != nil && caller.ID == e.UserID,
	}
}
