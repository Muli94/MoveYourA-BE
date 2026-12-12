package ranking

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
)

var (
	now      = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	december = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	proUntil = now.Add(24 * time.Hour)
	lapsed   = now.Add(-time.Hour)
)

type member struct {
	id       uuid.UUID
	meters   int
	proUntil *time.Time
}

// memoryRepo ranks members the way the SQL does: Pro after proAt, distance above 0, competition places.
type memoryRepo struct {
	members []member
}

func (r *memoryRepo) ranked(proAt time.Time) []Entry {
	var out []Entry
	for _, m := range r.members {
		if m.meters > 0 && m.proUntil != nil && m.proUntil.After(proAt) {
			out = append(out, Entry{UserID: m.id, DisplayName: m.id.String()[:4], DistanceMeters: m.meters})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DistanceMeters > out[j].DistanceMeters })
	for i := range out {
		out[i].Place = i + 1
		if i > 0 && out[i].DistanceMeters == out[i-1].DistanceMeters {
			out[i].Place = out[i-1].Place
		}
	}
	return out
}

func (r *memoryRepo) Count(_ context.Context, _, proAt time.Time) (int, error) {
	return len(r.ranked(proAt)), nil
}

func (r *memoryRepo) Page(_ context.Context, _, proAt time.Time, offset, limit int) ([]Entry, error) {
	all := r.ranked(proAt)
	if offset >= len(all) {
		return nil, nil
	}
	return all[offset:min(len(all), offset+limit)], nil
}

func (r *memoryRepo) Position(_ context.Context, _, proAt time.Time, id uuid.UUID) (Entry, bool, error) {
	for _, e := range r.ranked(proAt) {
		if e.UserID == id {
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}

func id(n byte) uuid.UUID {
	var u uuid.UUID
	u[15] = n
	return u
}

func board(t *testing.T, repo *memoryRepo, q Query) Board {
	t.Helper()
	q.Month = december
	if q.Limit == 0 {
		q.Limit = DefaultPageSize
	}
	b, err := NewService(repo, func() time.Time { return now }).Monthly(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMonthlyRanksOnlyProMembersWithDistance(t *testing.T) {
	t.Parallel()
	repo := &memoryRepo{members: []member{
		{id(1), 11_720, &proUntil},
		{id(2), 9000, &proUntil},
		{id(3), 9000, &proUntil},
		{id(4), 4200, &proUntil},
		{id(5), 50_000, nil},     // never had Pro
		{id(6), 40_000, &lapsed}, // Pro ended
		{id(7), 0, &proUntil},    // nothing this month
	}}

	b := board(t, repo, Query{})

	places := []int{}
	for _, e := range b.Entries {
		places = append(places, e.Place)
	}
	if b.RankedCount != 4 || len(places) != 4 || places[0] != 1 || places[1] != 2 || places[2] != 2 || places[3] != 4 {
		t.Fatalf("count %d, places %v", b.RankedCount, places)
	}
	if b.Viewer != ViewerAnonymous || b.Current != nil || b.NextOffset != 0 {
		t.Fatalf("board %+v", b)
	}
}

func TestMonthlyViewer(t *testing.T) {
	t.Parallel()
	repo := &memoryRepo{members: []member{{id(1), 5000, &proUntil}, {id(2), 3000, &proUntil}, {id(3), 3000, nil}}}

	tests := []struct {
		name        string
		caller      *account.User
		wantViewer  Viewer
		wantCurrent *int
	}{
		{"anonymous", nil, ViewerAnonymous, nil},
		{"signed in without Pro", &account.User{ID: id(3)}, ViewerFree, nil},
		{"Pro member gets their row", &account.User{ID: id(2), ProUntil: &proUntil}, ViewerPro, new(2)},
		{"Pro member without distance has no row", &account.User{ID: id(9), ProUntil: &proUntil}, ViewerPro, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := board(t, repo, Query{Caller: tt.caller})

			if b.Viewer != tt.wantViewer {
				t.Fatalf("viewer %s, want %s", b.Viewer, tt.wantViewer)
			}
			switch {
			case tt.wantCurrent == nil && b.Current != nil:
				t.Fatalf("current %+v, want none", b.Current)
			case tt.wantCurrent != nil && (b.Current == nil || b.Current.Place != *tt.wantCurrent):
				t.Fatalf("current %+v, want place %d", b.Current, *tt.wantCurrent)
			}
		})
	}
}

func TestMonthlyPinsTheCallerOutsideThePage(t *testing.T) {
	t.Parallel()
	repo := &memoryRepo{}
	for n := range byte(5) {
		repo.members = append(repo.members, member{id(n + 1), 10_000 - int(n)*1000, &proUntil})
	}

	b := board(t, repo, Query{Limit: 2, Caller: &account.User{ID: id(5), ProUntil: &proUntil}})

	if len(b.Entries) != 2 || b.Current == nil || b.Current.Place != 5 || b.NextOffset != 2 {
		t.Fatalf("board %+v", b)
	}
	last := board(t, repo, Query{Offset: 4, Limit: 2})
	if len(last.Entries) != 1 || last.NextOffset != 0 {
		t.Fatalf("last page %+v", last)
	}
}

func TestMonthlyRejectsAnInvalidPage(t *testing.T) {
	t.Parallel()
	svc := NewService(&memoryRepo{}, func() time.Time { return now })

	for _, q := range []Query{{Offset: -1, Limit: 10}, {Limit: 0}, {Limit: MaxPageSize + 1}} {
		if _, err := svc.Monthly(context.Background(), q); !errors.Is(err, ErrInvalidPage) {
			t.Errorf("%+v: err %v", q, err)
		}
	}
}

func TestStanding(t *testing.T) {
	t.Parallel()
	repo := &memoryRepo{members: []member{{id(1), 5000, &proUntil}, {id(2), 3000, &proUntil}, {id(3), 9000, nil}}}
	svc := NewService(repo, func() time.Time { return now })

	s, err := svc.Standing(context.Background(), account.User{ID: id(2), ProUntil: &proUntil}, december)
	if err != nil || s == nil || s.Entry.Place != 2 || s.RankedCount != 2 || s.Entry.DistanceMeters != 3000 || !s.Month.Equal(december) {
		t.Fatalf("standing %+v, err %v", s, err)
	}
	if s, _ := svc.Standing(context.Background(), account.User{ID: id(3)}, december); s != nil {
		t.Fatalf("a member without Pro is ranked: %+v", s)
	}
}
