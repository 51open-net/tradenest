package service

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/51open-net/tradenest/internal/module/user/model"
)

// NewAccount prepares an enabled account for insertion.
func NewAccount(username string, password []byte) (*model.User, error) {
	username = strings.TrimSpace(username)
	if username == "" || !utf8.ValidString(username) || utf8.RuneCountInString(username) > 191 {
		return nil, errors.New("username must contain 1 to 191 characters")
	}
	if len(bytes.TrimSpace(password)) == 0 || len(password) > 72 {
		return nil, errors.New("password must be non-blank and at most 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	return &model.User{Username: username, PasswordHash: hash, Status: "enabled"}, nil
}
