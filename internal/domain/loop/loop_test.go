package loop

import (
	"errors"
	"math"
	"testing"
)

func intPtr(n int) *int { return &n }

var limits = Limits{MinDistanceMeters: 1000, MaxDistanceMeters: 100_000}

func valid() Request {
	return Request{Lat: 52.2297, Lon: 21.0122, DistanceMeters: 5000, Seed: intPtr(7), Language: LanguagePL}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		change    func(*Request)
		wantField string
		wantErr   error
	}{
		{"valid", func(*Request) {}, "", nil},
		{"no seed", func(r *Request) { r.Seed = nil }, "", nil},
		{"distance at the maximum", func(r *Request) { r.DistanceMeters = 100_000 }, "", nil},
		{"lat out of range", func(r *Request) { r.Lat = 91 }, "lat", nil},
		{"lat not a number", func(r *Request) { r.Lat = math.NaN() }, "lat", nil},
		{"lon out of range", func(r *Request) { r.Lon = -181 }, "lon", nil},
		{"distance too small", func(r *Request) { r.DistanceMeters = 999 }, "distanceMeters", nil},
		{"distance too large", func(r *Request) { r.DistanceMeters = 100_001 }, "", ErrDistanceTooLarge},
		{"negative seed", func(r *Request) { r.Seed = intPtr(-1) }, "seed", nil},
		{"seed above int32", func(r *Request) { r.Seed = intPtr(math.MaxInt32 + 1) }, "seed", nil},
		{"unknown language", func(r *Request) { r.Language = "de" }, "language", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := valid()
			tt.change(&r)
			err := r.Validate(limits)

			ve, isValidation := errors.AsType[*ValidationError](err)
			switch {
			case tt.wantField != "":
				if !isValidation || ve.Field != tt.wantField {
					t.Fatalf("err %v, want a validation error on %s", err, tt.wantField)
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err %v, want %v", err, tt.wantErr)
				}
			case err != nil:
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestBBox(t *testing.T) {
	t.Parallel()

	r := Route{Coordinates: [][2]float64{{21, 52}, {21.2, 51.9}, {20.9, 52.1}, {21, 52}}}

	if got, want := r.BBox(), [4]float64{20.9, 51.9, 21.2, 52.1}; got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}
