package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/config"
	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/internal/module/user/dao"
	"github.com/51open-net/tradenest/internal/module/user/model"
	"github.com/51open-net/tradenest/pkg/db"
	"github.com/samber/do/v2"
)

type Service struct {
	users      user.UserDAO
	sessions   user.SessionDAO
	sessionTTL time.Duration
}

var _ user.Service = (*Service)(nil)

func New(i do.Injector) (user.Service, error) {
	cfg, err := do.Invoke[config.Config](i)
	if err != nil {
		return nil, err
	}

	dbConn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return nil, err
	}

	return &Service{
		users:      dao.NewUserDao(dbConn),
		sessions:   dao.NewSessionDao(dbConn),
		sessionTTL: cfg.Auth.SessionTTL,
	}, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (user.Session, error) {
	if err := ctx.Err(); err != nil {
		return user.Session{}, err
	}
	stored, err := s.users.FindOne(ctx, &model.UserFilter{Username: db.Eq(username), Status: db.Eq("enabled")})
	if err != nil || stored == nil || stored.Status != "enabled" || bcrypt.CompareHashAndPassword(stored.PasswordHash, []byte(password)) != nil {
		return user.Session{}, user.ErrInvalidCredentials
	}
	token, err := newSessionToken()
	if err != nil {
		return user.Session{}, fmt.Errorf("create session token: %w", err)
	}
	expiresAt := time.Now().Add(s.sessionTTL)
	if err := s.sessions.Create(ctx, &model.Session{UserID: stored.ID, SessionID: token, ExpiresAt: expiresAt}); err != nil {
		return user.Session{}, fmt.Errorf("store session: %w", err)
	}
	return user.Session{ID: token, User: *stored, ExpiresAt: expiresAt}, nil
}

func (s *Service) Current(ctx context.Context, sessionID string) (user.Session, error) {
	if err := ctx.Err(); err != nil {
		return user.Session{}, err
	}
	stored, err := s.sessions.FindOne(ctx, &model.SessionFilter{
		SessionID: db.Eq(sessionID),
		ExpiresAt: db.Gt(time.Now()),
		RevokedAt: db.EqOrNull(sql.NullTime{}),
	})
	if err != nil || stored == nil {
		return user.Session{}, user.ErrInvalidSession
	}
	account, err := s.users.FindOneByID(ctx, stored.UserID)
	if err != nil || account == nil || account.Status != "enabled" {
		return user.Session{}, user.ErrInvalidSession
	}
	return user.Session{ID: stored.SessionID, User: *account, ExpiresAt: stored.ExpiresAt}, nil
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	_, err := s.sessions.Update(ctx, &model.SessionFilter{SessionID: db.Eq(sessionID)}, map[string]any{"revoked_at": sql.NullTime{Time: time.Now(), Valid: true}})
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func newSessionToken() (string, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes[:]), nil
}
