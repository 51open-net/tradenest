package main

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/51open-net/tradenest/internal/config"
	"github.com/51open-net/tradenest/internal/module/user/model"
)

func TestCommandConfigFlag(t *testing.T) {
	for _, args := range [][]string{
		{"user", "create", "alice", "--password-stdin"},
		{"user", "add", "alice", "--password-stdin"},
		{"db", "migrate"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "missing.toml")
			root := newRootCommand()
			root.SetArgs(append(args, "--config", path))
			err := root.ExecuteContext(t.Context())
			var pathErr *fs.PathError
			if !errors.As(err, &pathErr) || pathErr.Path != path {
				t.Fatalf("expected config error for %q, got %v", path, err)
			}
		})
	}
}

type fakeDatabaseApp struct {
	migrateErr error
	calls      []string
}

func (a *fakeDatabaseApp) Migrate(context.Context) error {
	a.calls = append(a.calls, "migrate")
	return a.migrateErr
}

func (a *fakeDatabaseApp) Shutdown() error {
	a.calls = append(a.calls, "shutdown")
	return nil
}

func TestDatabaseMigrate(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"failure", errors.New("migration failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &fakeDatabaseApp{migrateErr: tc.err}
			cmd := newDatabaseCommand(func() (databaseApp, error) { return app, nil })
			cmd.SetArgs([]string{"migrate"})
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			var output strings.Builder
			cmd.SetOut(&output)
			err := cmd.ExecuteContext(t.Context())
			if !errors.Is(err, tc.err) || strings.Join(app.calls, ",") != "migrate,shutdown" {
				t.Fatalf("calls = %v, error = %v, want %v", app.calls, err, tc.err)
			}
			if strings.Contains(output.String(), "Database migration completed") != (tc.err == nil) {
				t.Fatalf("unexpected output: %q", output.String())
			}
		})
	}
}

func TestDatabaseMigrateSkipsInitialization(t *testing.T) {
	for _, arg := range []string{"--help", "extra"} {
		cmd := newDatabaseCommand(func() (databaseApp, error) {
			t.Fatalf("unexpected initialization for migrate %s", arg)
			return nil, nil
		})
		cmd.SetArgs([]string{"migrate", arg})
		cmd.SetOut(new(strings.Builder))
		cmd.SetErr(new(strings.Builder))
		if err := cmd.ExecuteContext(t.Context()); (err == nil) != (arg == "--help") {
			t.Fatalf("migrate %s: unexpected result %v", arg, err)
		}
	}
}

type fakeUserApp struct {
	account   *model.User
	insertErr error
	shutdowns int
}

func (a *fakeUserApp) CreateUser(_ context.Context, account *model.User) error {
	a.account = account
	return a.insertErr
}

func (a *fakeUserApp) Shutdown() error {
	a.shutdowns++
	return nil
}

func TestUserCreate(t *testing.T) {
	duplicate := errors.New("user already exists")
	for _, tc := range []struct {
		name      string
		args      []string
		input     string
		insertErr error
		wantErr   string
	}{
		{"create", []string{"create", "alice", "--password-stdin"}, " secret password \r\n", nil, ""},
		{"duplicate", []string{"add", "alice", "--password-stdin"}, " secret password \n", duplicate, duplicate.Error()},
		{"empty", []string{"create", "alice", "--password-stdin"}, "", nil, "password is required"},
		{"no terminal", []string{"create", "alice"}, "", nil, "--password-stdin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output strings.Builder
			app := &fakeUserApp{insertErr: tc.insertErr}
			cmd := newUserCommand(func() (userApp, error) {
				return app, nil
			})
			cmd.SilenceUsage = true
			cmd.SetArgs(tc.args)
			cmd.SetIn(strings.NewReader(tc.input))
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			err := cmd.ExecuteContext(t.Context())
			if app.shutdowns != 1 {
				t.Fatalf("Shutdown called %d times", app.shutdowns)
			}
			if tc.wantErr == "" || tc.insertErr != nil {
				if app.account == nil || app.account.Username != "alice" || app.account.Status != "enabled" {
					t.Fatal("unexpected account")
				}
				if err := bcrypt.CompareHashAndPassword(app.account.PasswordHash, []byte(" secret password ")); err != nil {
					t.Fatal(err)
				}
			} else if app.account != nil {
				t.Fatal("created an account after invalid input")
			}
			if tc.wantErr == "" {
				if err != nil || !strings.Contains(output.String(), "Created user") {
					t.Fatalf("create failed: %v, output = %s", err, &output)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(output.String(), "Created user") {
				t.Fatalf("got %v, want %q", err, tc.wantErr)
			}
			if strings.Contains(output.String(), "secret password") || strings.Contains(output.String(), "$2") {
				t.Fatal("password or hash leaked in output")
			}
		})
	}
}

func TestUserHelpSkipsInitialization(t *testing.T) {
	cmd := newUserCommand(func() (userApp, error) {
		t.Fatal("help initialized the CLI application")
		return nil, nil
	})
	cmd.SetArgs([]string{"create", "--help"})
	cmd.SetOut(new(strings.Builder))
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestNewCLICanceledCommand(t *testing.T) {
	application, err := newCLI(config.Config{
		Database: config.Database{Host: "127.0.0.1", Port: 3306, Name: "test_users"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := application.Shutdown(); err != nil {
			t.Fatal(err)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := application.Migrate(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Migrate() error = %v, want context.Canceled", err)
	}
	if err := application.CreateUser(ctx, &model.User{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("CreateUser() error = %v, want context.Canceled", err)
	}
}
