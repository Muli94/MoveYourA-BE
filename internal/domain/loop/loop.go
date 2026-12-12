// Package loop generates a walking loop that starts and ends where the user stands.
package loop

import (
	"fmt"
	"math"
)

// Language is the language of the turn-by-turn instructions.
type Language string

// Supported instruction languages, as in the app (D7).
const (
	LanguagePL Language = "pl"
	LanguageEN Language = "en"
)

// Limits are the distances the server accepts; they come from configuration.
type Limits struct {
	MinDistanceMeters int
	MaxDistanceMeters int
}

// Request asks for one loop.
type Request struct {
	Lat            float64
	Lon            float64
	DistanceMeters int
	// Seed picks another loop for the same point and distance; nil lets the provider choose.
	Seed     *int
	Language Language
}

// Validate checks the request against the business rules. Too long a distance is ErrDistanceTooLarge,
// because the app tells the user to pick a shorter one; everything else is a *ValidationError.
func (r Request) Validate(l Limits) error {
	switch {
	case !finite(r.Lat) || r.Lat < -90 || r.Lat > 90:
		return &ValidationError{Field: "lat", Reason: "must be a number in [-90, 90]"}
	case !finite(r.Lon) || r.Lon < -180 || r.Lon > 180:
		return &ValidationError{Field: "lon", Reason: "must be a number in [-180, 180]"}
	case r.DistanceMeters < l.MinDistanceMeters:
		return &ValidationError{Field: "distanceMeters", Reason: fmt.Sprintf("must be at least %d", l.MinDistanceMeters)}
	case r.DistanceMeters > l.MaxDistanceMeters:
		return fmt.Errorf("%w: at most %d metres", ErrDistanceTooLarge, l.MaxDistanceMeters)
	case r.Seed != nil && (*r.Seed < 0 || *r.Seed > math.MaxInt32):
		return &ValidationError{Field: "seed", Reason: "must be a whole number in [0, 2147483647]"}
	case r.Language != LanguagePL && r.Language != LanguageEN:
		return &ValidationError{Field: "language", Reason: "must be pl or en"}
	}
	return nil
}

// Step is one turn-by-turn instruction.
type Step struct {
	Instruction     string
	Type            int
	Name            string
	DistanceMeters  float64
	DurationSeconds float64
	// WayPoints are the [from, to] indexes into Route.Coordinates.
	WayPoints [2]int
}

// Route is one generated loop.
type Route struct {
	// Coordinates are [lon, lat], as in GeoJSON. The first equals the last.
	Coordinates     [][2]float64
	DistanceMeters  float64
	DurationSeconds float64
	Steps           []Step
}

// BBox returns [minLon, minLat, maxLon, maxLat] of the coordinates.
func (r Route) BBox() [4]float64 {
	b := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, c := range r.Coordinates {
		b[0], b[1] = min(b[0], c[0]), min(b[1], c[1])
		b[2], b[3] = max(b[2], c[0]), max(b[3], c[1])
	}
	return b
}

func finite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
