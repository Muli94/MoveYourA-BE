package http

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
)

type monthKey struct {
	user  uuid.UUID
	month time.Time
}

type total struct {
	meters    int
	reachedAt time.Time
}

// memoryStore stands in for PostgreSQL: users, walks and monthly totals behind the domain ports.
// Walk IDs count up from 1, so answers are the same on every run.
type memoryStore struct {
	mu     sync.Mutex
	users  map[uuid.UUID]account.User
	walks  []walk.Walk
	totals map[monthKey]total
}

func newMemoryStore() *memoryStore {
	return &memoryStore{users: map[uuid.UUID]account.User{}, totals: map[monthKey]total{}}
}

func (s *memoryStore) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func (s *memoryStore) Provision(_ context.Context, u account.User) (account.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.users[u.ID]; ok {
		existing.ProUntil = u.ProUntil
		u = existing
	}
	s.users[u.ID] = u
	return u, nil
}

func (s *memoryStore) Insert(_ context.Context, w walk.Walk) (walk.Walk, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.walks {
		if s.walks[i].UserID == w.UserID && s.walks[i].ClientWalkID == w.ClientWalkID {
			return s.walks[i], false, nil
		}
	}
	var id uuid.UUID
	id[15] = byte(len(s.walks) + 1)
	w.ID = id
	s.walks = append(s.walks, w)
	return w, true, nil
}

func (s *memoryStore) CountCountedOn(_ context.Context, userID uuid.UUID, date time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for i := range s.walks {
		w := &s.walks[i]
		if w.UserID == userID && w.Status == walk.StatusCounted && w.LocalStartDate.Equal(date) {
			n++
		}
	}
	return n, nil
}

func (s *memoryStore) AddToMonth(_ context.Context, userID uuid.UUID, month time.Time, meters int, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := monthKey{userID, month}
	s.totals[k] = total{meters: s.totals[k].meters + meters, reachedAt: at}
	return nil
}

func (s *memoryStore) ListCounted(_ context.Context, userID uuid.UUID) ([]walk.Counted, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []walk.Counted
	for i := range s.walks {
		w := &s.walks[i]
		if w.UserID == userID && w.Status == walk.StatusCounted {
			out = append(out, walk.Counted{LocalStartDate: w.LocalStartDate, DistanceMeters: w.DistanceMeters, DurationSeconds: w.DurationSeconds})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LocalStartDate.Before(out[j].LocalStartDate) })
	return out, nil
}

// setTotal puts another walker straight into a month, as if they had walked.
func (s *memoryStore) setTotal(u account.User, month time.Time, meters int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[u.ID] = u
	s.totals[monthKey{u.ID, month}] = total{meters: meters, reachedAt: testNow}
}

func (s *memoryStore) ranked(month, proAt time.Time) []ranking.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	type row struct {
		ranking.Entry
		reachedAt time.Time
	}
	var rows []row
	for k, t := range s.totals {
		u := s.users[k.user]
		if k.month.Equal(month) && t.meters > 0 && u.IsPro(proAt) {
			rows = append(rows, row{ranking.Entry{UserID: u.ID, DisplayName: u.DisplayName, DistanceMeters: t.meters}, t.reachedAt})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.DistanceMeters != b.DistanceMeters {
			return a.DistanceMeters > b.DistanceMeters
		}
		if !a.reachedAt.Equal(b.reachedAt) {
			return a.reachedAt.Before(b.reachedAt)
		}
		return a.UserID.String() < b.UserID.String()
	})
	out := make([]ranking.Entry, len(rows))
	for i, r := range rows {
		out[i] = r.Entry
		out[i].Place = i + 1
		if i > 0 && r.DistanceMeters == out[i-1].DistanceMeters {
			out[i].Place = out[i-1].Place
		}
	}
	return out
}

func (s *memoryStore) Count(_ context.Context, month, proAt time.Time) (int, error) {
	return len(s.ranked(month, proAt)), nil
}

func (s *memoryStore) Page(_ context.Context, month, proAt time.Time, offset, limit int) ([]ranking.Entry, error) {
	all := s.ranked(month, proAt)
	if offset >= len(all) {
		return nil, nil
	}
	return all[offset:min(len(all), offset+limit)], nil
}

func (s *memoryStore) Position(_ context.Context, month, proAt time.Time, userID uuid.UUID) (ranking.Entry, bool, error) {
	for _, e := range s.ranked(month, proAt) {
		if e.UserID == userID {
			return e, true, nil
		}
	}
	return ranking.Entry{}, false, nil
}
