package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/loop"
)

const maxRequestBytes = 4 << 10

// loopRequestBody takes numbers as float64 so a fractional value is a clear 400, not a decoding error.
type loopRequestBody struct {
	Lat            *float64 `json:"lat"`
	Lon            *float64 `json:"lon"`
	DistanceMeters *float64 `json:"distanceMeters"`
	Seed           *float64 `json:"seed"`
	Language       *string  `json:"language"`
}

type instructionDTO struct {
	Text            string  `json:"text"`
	Type            int     `json:"type"`
	Name            string  `json:"name"`
	DistanceMeters  float64 `json:"distanceMeters"`
	DurationSeconds float64 `json:"durationSeconds"`
	WayPoints       [2]int  `json:"wayPoints"`
}

type loopResponse struct {
	Polyline        [][2]float64     `json:"polyline"`
	DistanceMeters  float64          `json:"distanceMeters"`
	DurationSeconds float64          `json:"durationSeconds"`
	Instructions    []instructionDTO `json:"instructions"`
	Bbox            [4]float64       `json:"bbox"`
}

type loopHandler struct {
	loops LoopGenerator
	log   *slog.Logger
}

func (h *loopHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, apiErr := decodeLoopRequest(w, r)
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}

	started := time.Now()
	route, err := h.loops.Generate(r.Context(), req)
	elapsed := time.Since(started).Milliseconds()
	if err != nil {
		apiErr := toAPIError(err)
		level := slog.LevelWarn
		if apiErr == errInternal || errors.Is(err, loop.ErrAccessDenied) {
			level = slog.LevelError
		}
		// Location is never logged: a loop starts at the user's home.
		h.log.Log(r.Context(), level, "loop failed", "distance_m", req.DistanceMeters, "seed", seedAttr(req.Seed), "duration_ms", elapsed, "error", err.Error())
		if apiErr != nil {
			writeError(w, apiErr)
		}
		return
	}

	h.log.InfoContext(r.Context(), "loop served", "distance_m", req.DistanceMeters, "seed", seedAttr(req.Seed), "route_m", route.DistanceMeters, "duration_ms", elapsed)
	writeJSON(w, http.StatusOK, toLoopResponse(route))
}

// decodeLoopRequest checks types and presence; the ranges are the domain's rules (loop.Request.Validate).
func decodeLoopRequest(w http.ResponseWriter, r *http.Request) (loop.Request, *apiError) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var body loopRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return loop.Request{}, badRequest("body must be a JSON object")
	}
	switch {
	case body.Lat == nil:
		return loop.Request{}, badRequest("lat is required")
	case body.Lon == nil:
		return loop.Request{}, badRequest("lon is required")
	case body.DistanceMeters == nil || !isWhole(*body.DistanceMeters):
		return loop.Request{}, badRequest("distanceMeters must be a whole number of metres")
	case body.Seed != nil && !isWhole(*body.Seed):
		return loop.Request{}, badRequest("seed must be a whole number")
	}

	req := loop.Request{
		Lat:            *body.Lat,
		Lon:            *body.Lon,
		DistanceMeters: clamp(*body.DistanceMeters, math.MinInt32, math.MaxInt32),
		Language:       loop.LanguagePL,
	}
	if body.Seed != nil {
		// A seed outside int32 becomes one just outside it, which the domain rejects.
		seed := clamp(*body.Seed, -1, math.MaxInt32+1)
		req.Seed = &seed
	}
	if body.Language != nil {
		req.Language = loop.Language(*body.Language)
	}
	return req, nil
}

func toLoopResponse(route loop.Route) loopResponse {
	bbox := route.BBox()
	resp := loopResponse{
		Polyline:        make([][2]float64, len(route.Coordinates)),
		DistanceMeters:  round(route.DistanceMeters, 1),
		DurationSeconds: round(route.DurationSeconds, 1),
		Instructions:    make([]instructionDTO, 0, len(route.Steps)),
		// Rounding is monotonic, so the rounded box still bounds the rounded polyline.
		Bbox: [4]float64{round(bbox[0], 6), round(bbox[1], 6), round(bbox[2], 6), round(bbox[3], 6)},
	}
	for i, c := range route.Coordinates {
		resp.Polyline[i] = [2]float64{round(c[0], 6), round(c[1], 6)}
	}
	for _, s := range route.Steps {
		resp.Instructions = append(resp.Instructions, instructionDTO{
			Text:            s.Instruction,
			Type:            s.Type,
			Name:            s.Name,
			DistanceMeters:  round(s.DistanceMeters, 1),
			DurationSeconds: round(s.DurationSeconds, 1),
			WayPoints:       s.WayPoints,
		})
	}
	return resp
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func isWhole(f float64) bool {
	return f == math.Trunc(f) && !math.IsInf(f, 0)
}

// clamp converts a whole JSON number to int without overflowing: an absurd value stays out of range
// for the domain to reject, instead of wrapping around into a valid one.
func clamp(f, lo, hi float64) int {
	return int(max(lo, min(hi, f)))
}

func seedAttr(seed *int) slog.Value {
	if seed == nil {
		return slog.StringValue("none")
	}
	return slog.IntValue(*seed)
}
