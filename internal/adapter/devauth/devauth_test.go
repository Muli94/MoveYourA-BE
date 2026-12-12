package devauth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
)

type fakeAccounts struct {
	id       uuid.UUID
	name     string
	proUntil *time.Time
}

func (f *fakeAccounts) Provision(_ context.Context, id uuid.UUID, name string, proUntil *time.Time) (account.User, error) {
	f.id, f.name, f.proUntil = id, name, proUntil
	return account.User{ID: id, DisplayName: name, ProUntil: proUntil}, nil
}

var now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

const id = "6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c"

func TestAuthenticate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		token   string
		wantPro bool
		wantErr bool
	}{
		{"free", "dev:" + id, false, false},
		{"pro", "dev:" + id + ":pro", true, false},
		{"not a dev token", "eyJhbGciOi.x.y", false, true},
		{"not a uuid", "dev:alice", false, true},
		{"nil uuid", "dev:00000000-0000-0000-0000-000000000000", false, true},
		{"unknown tag", "dev:" + id + ":admin", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			accounts := &fakeAccounts{}

			u, err := New(accounts, func() time.Time { return now }).Authenticate(context.Background(), tt.token)

			if tt.wantErr {
				if !errors.Is(err, account.ErrUnauthenticated) || accounts.id != uuid.Nil {
					t.Fatalf("err %v, provisioned %s", err, accounts.id)
				}
				return
			}
			if err != nil || u.ID.String() != id || u.DisplayName != "Walker 6f1c0b" || u.IsPro(now) != tt.wantPro {
				t.Fatalf("user %+v, err %v", u, err)
			}
			if tt.wantPro && !accounts.proUntil.Equal(now.AddDate(0, 0, ProDays)) {
				t.Fatalf("pro until %s", accounts.proUntil)
			}
		})
	}
}
