package service

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/internal/module/user/model"
	"github.com/51open-net/tradenest/pkg/db"
	"gorm.io/gorm"
)

func TestNewAccountValidation(t *testing.T) {
	for _, tc := range []struct{ name, password string }{
		{"  ", "secret"},
		{strings.Repeat("a", 192), "secret"},
		{"alice", " "},
		{"alice", strings.Repeat("a", 73)},
	} {
		if _, err := NewAccount(tc.name, []byte(tc.password)); err == nil {
			t.Errorf("accepted username length %d, password length %d", len(tc.name), len(tc.password))
		}
	}
}

func TestNewAccountLoginAndSessions(t *testing.T) {
	account, err := NewAccount(" alice ", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	users := &fakeUserDAO{}
	if err := users.Create(t.Context(), account); err != nil {
		t.Fatal(err)
	}
	service := &Service{users: users, sessions: &fakeSessionDAO{}, sessionTTL: time.Hour}
	if _, err := service.Login(t.Context(), "alice", "wrong"); err != user.ErrInvalidCredentials {
		t.Fatalf("wrong password: %v", err)
	}
	session, err := service.Login(t.Context(), "alice", "secret")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if session.User.Username != "alice" || session.ID == "" {
		t.Fatalf("session = %#v", session)
	}
	if _, err := service.Current(context.Background(), session.ID); err != nil {
		t.Fatalf("Current() error = %v", err)
	}
	if err := service.Logout(context.Background(), session.ID); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Current(context.Background(), session.ID); err != user.ErrInvalidSession {
		t.Fatalf("Current() after logout error = %v, want %v", err, user.ErrInvalidSession)
	}
	account.Status = "disabled"
	if _, err := service.Login(t.Context(), "alice", "secret"); err != user.ErrInvalidCredentials {
		t.Fatalf("disabled account: %v", err)
	}
}

type fakeUserDAO struct {
	users map[int64]*model.User
}

func (d *fakeUserDAO) Create(_ context.Context, user *model.User, _ ...db.Option) error {
	if d.users == nil {
		d.users = make(map[int64]*model.User)
	}
	user.ID = int64(len(d.users) + 1)
	d.users[user.ID] = user
	return nil
}

func (d *fakeUserDAO) FindOne(_ context.Context, filter *model.UserFilter, _ ...db.Option) (*model.User, error) {
	for _, user := range d.users {
		if filter != nil && len(filter.Username.Args) > 0 && user.Username == filter.Username.Args[0] {
			return user, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (d *fakeUserDAO) FindOneByID(_ context.Context, id int64) (*model.User, error) {
	user, ok := d.users[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return user, nil
}

type fakeSessionDAO struct {
	sessions map[string]*model.Session
}

func (d *fakeSessionDAO) Create(_ context.Context, session *model.Session, _ ...db.Option) error {
	if d.sessions == nil {
		d.sessions = make(map[string]*model.Session)
	}
	d.sessions[session.SessionID] = session
	return nil
}

func (d *fakeSessionDAO) FindOne(_ context.Context, filter *model.SessionFilter, _ ...db.Option) (*model.Session, error) {
	for _, session := range d.sessions {
		if filter != nil && len(filter.SessionID.Args) > 0 && session.SessionID == filter.SessionID.Args[0] &&
			session.ExpiresAt.After(time.Now()) && !session.RevokedAt.Valid {
			return session, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (d *fakeSessionDAO) Update(_ context.Context, filter *model.SessionFilter, update map[string]any) (int64, error) {
	for _, session := range d.sessions {
		if filter != nil && len(filter.SessionID.Args) > 0 && session.SessionID == filter.SessionID.Args[0] {
			if revoked, ok := update["revoked_at"].(sql.NullTime); ok {
				session.RevokedAt = revoked
			}
			return 1, nil
		}
	}
	return 0, nil
}
