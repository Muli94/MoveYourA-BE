package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/walk"
)

const monthLayout = "2006-01"

// WalkRecorder records an uploaded walk; *walk.Service implements it.
type WalkRecorder interface {
	Record(ctx context.Context, userID uuid.UUID, in walk.Input) (walk.Recorded, error)
}

// walkRequestBody takes numbers as float64 and the rest as strings, so every wrong field becomes a field error.
type walkRequestBody struct {
	ClientWalkID            *string  `json:"clientWalkId"`
	StartedAt               *string  `json:"startedAt"`
	EndedAt                 *string  `json:"endedAt"`
	TimeZone                *string  `json:"timeZone"`
	DistanceMeters          *float64 `json:"distanceMeters"`
	DurationSeconds         *float64 `json:"durationSeconds"`
	Outcome                 *string  `json:"outcome"`
	RequestedDistanceMeters *float64 `json:"requestedDistanceMeters"`
	RouteDistanceMeters     *float64 `json:"routeDistanceMeters"`
}

type walkResponse struct {
	ID              string `json:"id"`
	ClientWalkID    string `json:"clientWalkId"`
	StartedAt       string `json:"startedAt"`
	EndedAt         string `json:"endedAt"`
	TimeZone        string `json:"timeZone"`
	LocalStartDate  string `json:"localStartDate"`
	DistanceMeters  int    `json:"distanceMeters"`
	DurationSeconds int    `json:"durationSeconds"`
	Outcome         string `json:"outcome"`
	Status          string `json:"status"`
	// Month is the month the walk counts for; MonthDistanceAddedMeters is what it added to that month's ranking.
	Month                    string `json:"month"`
	MonthDistanceAddedMeters int    `json:"monthDistanceAddedMeters"`
}

type walksHandler struct {
	walks WalkRecorder
	log   *slog.Logger
}

// ServeHTTP answers POST /walks: 201 for a new walk, 200 for one uploaded before.
func (h *walksHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r.Context())
	in, apiErr := decodeWalkRequest(w, r)
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}
	rec, err := h.walks.Record(r.Context(), user.ID, in)
	if err != nil {
		respondError(w, r, h.log, "walk not recorded", err)
		return
	}
	// Never the times or the user: a walk's timestamps tied to a person are not for logs.
	h.log.InfoContext(r.Context(), "walk recorded", "created", rec.Created, "status", string(rec.Walk.Status), "flag", string(rec.Walk.FlagReason))
	status := http.StatusOK
	if rec.Created {
		status = http.StatusCreated
	}
	writeJSON(w, status, toWalkResponse(rec.Walk))
}

func decodeWalkRequest(w http.ResponseWriter, r *http.Request) (walk.Input, *apiError) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var body walkRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return walk.Input{}, badRequest("body must be a JSON object")
	}
	fields := map[string]string{}
	in := walk.Input{
		ClientWalkID:            uuidField(fields, "clientWalkId", body.ClientWalkID),
		StartedAt:               timeField(fields, "startedAt", body.StartedAt),
		EndedAt:                 timeField(fields, "endedAt", body.EndedAt),
		TimeZone:                stringField(fields, "timeZone", body.TimeZone),
		DistanceMeters:          wholeField(fields, "distanceMeters", body.DistanceMeters),
		DurationSeconds:         wholeField(fields, "durationSeconds", body.DurationSeconds),
		Outcome:                 walk.Outcome(stringField(fields, "outcome", body.Outcome)),
		RequestedDistanceMeters: wholeField(fields, "requestedDistanceMeters", body.RequestedDistanceMeters),
		RouteDistanceMeters:     wholeField(fields, "routeDistanceMeters", body.RouteDistanceMeters),
	}
	// Report the domain's rules for the fields that were well formed too, so one answer lists every problem.
	if ve, ok := errors.AsType[*walk.ValidationError](in.Validate()); ok {
		for name, reason := range ve.Fields {
			if _, seen := fields[name]; !seen {
				fields[name] = reason
			}
		}
	}
	if len(fields) > 0 {
		return walk.Input{}, invalidWalk(fields)
	}
	return in, nil
}

func stringField(fields map[string]string, name string, v *string) string {
	if v == nil {
		fields[name] = "is required"
		return ""
	}
	return *v
}

func uuidField(fields map[string]string, name string, v *string) uuid.UUID {
	s := stringField(fields, name, v)
	if v == nil {
		return uuid.Nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		fields[name] = "must be a UUID"
	}
	return id
}

func timeField(fields map[string]string, name string, v *string) time.Time {
	s := stringField(fields, name, v)
	if v == nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		fields[name] = "must be an ISO 8601 timestamp with a zone, such as 2026-12-02T15:04:00Z"
	}
	return t
}

func wholeField(fields map[string]string, name string, v *float64) int {
	if v == nil {
		fields[name] = "is required"
		return 0
	}
	if !isWhole(*v) {
		fields[name] = "must be a whole number"
		return 0
	}
	// An absurd value stays out of range for the domain to reject.
	return clamp(*v, math.MinInt32, math.MaxInt32+1)
}

func toWalkResponse(w walk.Walk) walkResponse {
	added := 0
	if w.Ranked {
		added = w.DistanceMeters
	}
	return walkResponse{
		ID:                       w.ID.String(),
		ClientWalkID:             w.ClientWalkID.String(),
		StartedAt:                w.StartedAt.UTC().Format(time.RFC3339),
		EndedAt:                  w.EndedAt.UTC().Format(time.RFC3339),
		TimeZone:                 w.TimeZone,
		LocalStartDate:           w.LocalStartDate.Format(time.DateOnly),
		DistanceMeters:           w.DistanceMeters,
		DurationSeconds:          w.DurationSeconds,
		Outcome:                  string(w.Outcome),
		Status:                   string(w.Status),
		Month:                    w.Month().Format(monthLayout),
		MonthDistanceAddedMeters: added,
	}
}
