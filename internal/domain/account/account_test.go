package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNormalizeDisplayName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in, want string
		wantErr  bool
	}{
		{"Wędrowny Wiesiek", "Wędrowny Wiesiek", false},
		{"  Ala   Kot \t", "Ala Kot", false},
		{"Ął", "Ął", false},
		{"A", "", true},
		{"   ", "", true},
		{"Łukasz Bardzo Długie Nazwisko X", "", true}, // 31 characters
	}
	for _, tt := range tests {
		got, err := NormalizeDisplayName(tt.in)
		if got != tt.want || errors.Is(err, ErrInvalidUser) != tt.wantErr {
			t.Errorf("%q: got %q, err %v", tt.in, got, err)
		}
	}
}

func TestIsPro(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Second), now

	switch {
	case (User{}).IsPro(now):
		t.Error("never had Pro")
	case !(User{ProUntil: &later}).IsPro(now):
		t.Error("Pro until later")
	case (User{ProUntil: &earlier}).IsPro(now):
		t.Error("Pro ends at now")
	}
}

type fakeRepo struct{ got User }

func (r *fakeRepo) Provision(_ context.Context, u User) (User, error) {
	r.got = u
	return u, nil
}

func TestProvision(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	svc := NewService(repo, func() time.Time { return now })
	id := uuid.MustParse("00000000-0000-4000-8000-000000000001")

	u, err := svc.Provision(context.Background(), id, " Ala ", nil)
	if err != nil || u.DisplayName != "Ala" || u.WeeklyGoalMeters != DefaultWeeklyGoalMeters || !u.CreatedAt.Equal(now) {
		t.Fatalf("user %+v, err %v", u, err)
	}
	if _, err := svc.Provision(context.Background(), uuid.Nil, "Ala", nil); !errors.Is(err, ErrInvalidUser) {
		t.Fatalf("nil id: err %v", err)
	}
}
