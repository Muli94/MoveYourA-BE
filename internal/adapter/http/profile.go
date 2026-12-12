package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/profile"
)

// ProfileReader builds a walker's profile; *profile.Service implements it.
type ProfileReader interface {
	Get(ctx context.Context, user account.User, loc *time.Location) (profile.Summary, error)
}

type profileWeek struct {
	DistanceMeters int `json:"distanceMeters"`
	GoalMeters     int `json:"goalMeters"`
	WalkCount      int `json:"walkCount"`
	StreakWeeks    int `json:"streakWeeks"`
}

type profileRanking struct {
	Month          string `json:"month"`
	Place          int    `json:"place"`
	RankedCount    int    `json:"rankedCount"`
	DistanceMeters int    `json:"distanceMeters"`
}

type profileAllTime struct {
	DistanceMeters  int `json:"distanceMeters"`
	WalkCount       int `json:"walkCount"`
	DurationSeconds int `json:"durationSeconds"`
}

type profileRecords struct {
	LongestWalkMeters  *int `json:"longestWalkMeters"`
	LongestStreakWeeks *int `json:"longestStreakWeeks"`
	AverageWalkMeters  *int `json:"averageWalkMeters"`
}

type profileResponse struct {
	DisplayName  string          `json:"displayName"`
	WalkingSince string          `json:"walkingSince"`
	Week         profileWeek     `json:"week"`
	Ranking      *profileRanking `json:"ranking"`
	AllTime      profileAllTime  `json:"allTime"`
	Records      profileRecords  `json:"records"`
}

type profileHandler struct {
	profiles ProfileReader
	log      *slog.Logger
}

// ServeHTTP answers GET /me/profile, cut in the time zone of X-Time-Zone.
func (h *profileHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r.Context())
	loc, apiErr := requestLocation(r)
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}
	s, err := h.profiles.Get(r.Context(), user, loc)
	if err != nil {
		respondError(w, r, h.log, "profile failed", err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, toProfileResponse(s))
}

func toProfileResponse(s profile.Summary) profileResponse {
	resp := profileResponse{
		DisplayName:  s.DisplayName,
		WalkingSince: s.WalkingSince.Format(monthLayout),
		Week:         profileWeek(s.Week),
		AllTime:      profileAllTime(s.AllTime),
		Records:      profileRecords(s.Records),
	}
	if s.Ranking != nil {
		resp.Ranking = &profileRanking{
			Month:          s.Ranking.Month.Format(monthLayout),
			Place:          s.Ranking.Entry.Place,
			RankedCount:    s.Ranking.RankedCount,
			DistanceMeters: s.Ranking.Entry.DistanceMeters,
		}
	}
	return resp
}
