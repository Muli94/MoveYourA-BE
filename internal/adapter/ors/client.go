// Package ors is the openrouteservice adapter: it implements loop.RouteProvider with the foot-walking round trip
// and translates openrouteservice answers into the loop package's types and errors.
package ors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/loop"
)

// Internal error codes from the openrouteservice error reference.
const (
	codeLimitExceeded = 2004
	codeRouteNotFound = 2009
	codePointNotFound = 2010
)

const (
	directionsPath    = "/v2/directions/foot-walking/geojson"
	maxResponseBytes  = 32 << 20
	defaultRetryAfter = time.Minute
)

// ErrInvalidResponse is an answer that is not a usable route. It is wrapped together with loop.ErrProviderUnavailable.
var ErrInvalidResponse = errors.New("ors: invalid response")

// Error is a non-2xx answer from openrouteservice, wrapped inside the loop error it maps to.
type Error struct {
	Status  int
	Code    int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("ors: status %d, code %d: %s", e.Status, e.Code, e.Message)
}

// Client calls openrouteservice.
type Client struct {
	baseURL string
	apiKey  string
	points  int
	http    *http.Client
}

// Option changes one setting of the client.
type Option func(*Client)

// WithTimeout bounds one call, 12s by default.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.http.Timeout = d }
}

// WithRoundTripPoints sets how many points openrouteservice spreads the loop over, 3 by default.
func WithRoundTripPoints(n int) Option {
	return func(c *Client) { c.points = n }
}

// NewClient builds a client. An empty apiKey sends no Authorization header (a self-hosted instance).
func NewClient(baseURL, apiKey string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		points:  3,
		http:    &http.Client{Timeout: 12 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type requestBody struct {
	Coordinates  [][2]float64   `json:"coordinates"`
	Options      requestOptions `json:"options"`
	Language     string         `json:"language"`
	Instructions bool           `json:"instructions"`
	Units        string         `json:"units"`
	Elevation    bool           `json:"elevation"`
}

type requestOptions struct {
	RoundTrip roundTripOptions `json:"round_trip"`
}

type roundTripOptions struct {
	Length int  `json:"length"`
	Points int  `json:"points"`
	Seed   *int `json:"seed,omitempty"`
}

// RoundTrip asks for one walking loop that starts and ends at the requested point.
func (c *Client) RoundTrip(ctx context.Context, req loop.Request) (loop.Route, error) {
	payload, err := json.Marshal(requestBody{
		Coordinates: [][2]float64{{req.Lon, req.Lat}},
		Options: requestOptions{RoundTrip: roundTripOptions{
			Length: req.DistanceMeters,
			Points: c.points,
			Seed:   req.Seed,
		}},
		Language:     string(req.Language),
		Instructions: true,
		Units:        "m",
		Elevation:    false,
	})
	if err != nil {
		return loop.Route{}, fmt.Errorf("ors: encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+directionsPath, bytes.NewReader(payload))
	if err != nil {
		return loop.Route{}, fmt.Errorf("ors: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/geo+json, application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", c.apiKey)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return loop.Route{}, transportError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }() // the body is fully read below; a close error changes nothing

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return loop.Route{}, transportError(ctx, err)
	}
	if len(raw) > maxResponseBytes {
		return loop.Route{}, invalid(fmt.Errorf("body over %d bytes", maxResponseBytes))
	}
	if resp.StatusCode != http.StatusOK {
		return loop.Route{}, statusError(resp, raw)
	}
	return parseRoute(raw)
}

func transportError(ctx context.Context, err error) error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return fmt.Errorf("ors: %w", context.Canceled)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%w: %w", loop.ErrProviderTimeout, err)
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return fmt.Errorf("%w: %w", loop.ErrProviderTimeout, err)
	}
	return fmt.Errorf("%w: %w", loop.ErrProviderUnavailable, err)
}

func invalid(detail error) error {
	return fmt.Errorf("%w: %w: %w", loop.ErrProviderUnavailable, ErrInvalidResponse, detail)
}

// statusError maps a non-2xx answer to the loop error it means.
func statusError(resp *http.Response, raw []byte) error {
	e := parseError(resp.StatusCode, raw)
	switch {
	case e.Status == http.StatusForbidden:
		return fmt.Errorf("%w: %w", loop.ErrAccessDenied, e)
	case e.Status == http.StatusTooManyRequests:
		return &loop.RetryError{Err: fmt.Errorf("%w: %w", loop.ErrRateLimited, e), After: retryAfter(resp)}
	case e.Code == codeRouteNotFound || e.Code == codePointNotFound:
		return fmt.Errorf("%w: %w", loop.ErrNoRoute, e)
	case e.Code == codeLimitExceeded:
		return fmt.Errorf("%w: %w", loop.ErrDistanceTooLarge, e)
	case e.Status == http.StatusUnauthorized:
		return fmt.Errorf("%w: key rejected, check ORS_API_KEY: %w", loop.ErrProviderUnavailable, e)
	default:
		return fmt.Errorf("%w: %w", loop.ErrProviderUnavailable, e)
	}
}

func parseError(status int, raw []byte) *Error {
	e := &Error{Status: status}
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) != nil || len(envelope.Error) == 0 {
		return e
	}
	var detail struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	var text string
	switch {
	case json.Unmarshal(envelope.Error, &detail) == nil:
		e.Code, e.Message = detail.Code, detail.Message
	case json.Unmarshal(envelope.Error, &text) == nil:
		e.Message = text
	}
	return e
}

func retryAfter(resp *http.Response) time.Duration {
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return defaultRetryAfter
}

type geoJSON struct {
	Features []struct {
		Geometry struct {
			Coordinates [][]float64 `json:"coordinates"`
		} `json:"geometry"`
		Properties struct {
			Summary struct {
				Distance float64 `json:"distance"`
				Duration float64 `json:"duration"`
			} `json:"summary"`
			Segments []struct {
				Steps []struct {
					Instruction string  `json:"instruction"`
					Type        int     `json:"type"`
					Name        string  `json:"name"`
					Distance    float64 `json:"distance"`
					Duration    float64 `json:"duration"`
					WayPoints   []int   `json:"way_points"`
				} `json:"steps"`
			} `json:"segments"`
		} `json:"properties"`
	} `json:"features"`
}

func parseRoute(raw []byte) (loop.Route, error) {
	var doc geoJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return loop.Route{}, invalid(err)
	}
	if len(doc.Features) == 0 {
		return loop.Route{}, invalid(errors.New("no features"))
	}
	feature := doc.Features[0]

	coords := feature.Geometry.Coordinates
	if len(coords) < 2 {
		return loop.Route{}, invalid(fmt.Errorf("%d coordinates", len(coords)))
	}
	route := loop.Route{
		Coordinates:     make([][2]float64, len(coords)),
		DistanceMeters:  feature.Properties.Summary.Distance,
		DurationSeconds: feature.Properties.Summary.Duration,
	}
	for i, p := range coords {
		if len(p) < 2 || !finite(p[0]) || !finite(p[1]) {
			return loop.Route{}, invalid(fmt.Errorf("coordinate %d is %v", i, p))
		}
		route.Coordinates[i] = [2]float64{p[0], p[1]}
	}

	for _, segment := range feature.Properties.Segments {
		for _, s := range segment.Steps {
			if len(s.WayPoints) != 2 {
				return loop.Route{}, invalid(fmt.Errorf("step way_points %v", s.WayPoints))
			}
			route.Steps = append(route.Steps, loop.Step{
				Instruction:     s.Instruction,
				Type:            s.Type,
				Name:            streetName(s.Name),
				DistanceMeters:  s.Distance,
				DurationSeconds: s.Duration,
				WayPoints:       [2]int{s.WayPoints[0], s.WayPoints[1]},
			})
		}
	}
	return route, nil
}

// streetName turns openrouteservice's "-" for an unnamed way into "".
func streetName(name string) string {
	if name == "-" {
		return ""
	}
	return name
}

func finite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
