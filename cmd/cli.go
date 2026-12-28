package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/go-sql-driver/mysql"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gorm.io/gorm/logger"

	"github.com/51open-net/tradenest/internal/config"
	marketdao "github.com/51open-net/tradenest/internal/module/market/dao"
	tradedao "github.com/51open-net/tradenest/internal/module/trade/dao"
	"github.com/51open-net/tradenest/internal/module/user/dao"
	"github.com/51open-net/tradenest/internal/module/user/model"
	userservice "github.com/51open-net/tradenest/internal/module/user/service"
)

func newRootCommand() *cobra.Command {
	command := &cobra.Command{
		Use:           "tradenest",
		Short:         "TradeNest stock trading review server",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.SetOut(os.Stdout)
	command.SetErr(os.Stderr)
	var configPath string
	command.PersistentFlags().StringVar(&configPath, "config", "configs/config.toml", "path to the TOML configuration file")
	command.AddCommand(newDatabaseCommand(func() (databaseApp, error) { return openCLI(configPath) }))
	command.AddCommand(newUserCommand(func() (userApp, error) { return openCLI(configPath) }))
	command.AddCommand(&cobra.Command{
		Use:   "serve",
		Short: "Start the TradeNest server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd.Context(), configPath, cmd.OutOrStdout())
		},
	})
	return command
}

func openCLI(configPath string) (*cliApp, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	return newCLI(cfg)
}

type databaseApp interface {
	Migrate(context.Context) error
	Shutdown() error
}

func newDatabaseCommand(open func() (databaseApp, error)) *cobra.Command {
	database := &cobra.Command{Use: "db", Short: "Manage the TradeNest database"}
	database.AddCommand(&cobra.Command{
		Use:   "migrate",
		Short: "Create missing tables and update the schema in the configured database",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			application, err := open()
			if err != nil {
				return err
			}
			if err := errors.Join(application.Migrate(cmd.Context()), application.Shutdown()); err != nil {
				return err
			}
			cmd.Println("Database migration completed")
			return nil
		},
	})
	return database
}

type userApp interface {
	CreateUser(context.Context, *model.User) error
	Shutdown() error
}

func newUserCommand(open func() (userApp, error)) *cobra.Command {
	users := &cobra.Command{Use: "user", Short: "Manage TradeNest users"}
	var stdin bool
	add := &cobra.Command{
		Use:     "create <username>",
		Aliases: []string{"add"},
		Short:   "Create an enabled user and prompt for the password",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			application, err := open()
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, application.Shutdown()) }()
			password, err := readPassword(cmd, stdin)
			if err != nil {
				return err
			}
			defer clear(password)
			account, err := userservice.NewAccount(args[0], password)
			if err != nil {
				return err
			}
			if err := application.CreateUser(cmd.Context(), account); err != nil {
				return err
			}
			cmd.Printf("Created user %q\n", account.Username)
			return nil
		},
	}
	add.Flags().BoolVar(&stdin, "password-stdin", false, "Read one line from standard input without confirmation")
	users.AddCommand(add)
	return users
}

func readPassword(cmd *cobra.Command, stdin bool) ([]byte, error) {
	in := cmd.InOrStdin()
	if stdin {
		scanner := bufio.NewScanner(in)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return nil, fmt.Errorf("read password: %w", err)
			}
			return nil, errors.New("password is required")
		}
		return scanner.Bytes(), nil
	}
	file, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return nil, errors.New("use --password-stdin when running without a terminal")
	}
	prompt := func(label string) ([]byte, error) {
		cmd.PrintErr(label)
		value, err := term.ReadPassword(int(file.Fd()))
		cmd.PrintErrln()
		return value, err
	}
	password, err := prompt("Password: ")
	if err != nil {
		return nil, fmt.Errorf("read password: %w", err)
	}
	confirm, err := prompt("Confirm password: ")
	defer clear(confirm)
	if err != nil {
		return nil, fmt.Errorf("confirm password: %w", err)
	}
	if !bytes.Equal(password, confirm) {
		return nil, errors.New("passwords do not match")
	}
	return password, nil
}

type cliApp struct {
	database *config.DatabaseClient
}

func newCLI(cfg config.Config) (*cliApp, error) {
	client, err := config.NewDatabaseClient(cfg.Database)
	if err != nil {
		return nil, err
	}
	return &cliApp{database: client}, nil
}

func (c *cliApp) Shutdown() error {
	return c.database.Shutdown()
}

func (c *cliApp) Migrate(ctx context.Context) error {
	if err := c.migrateUsers(ctx); err != nil {
		return err
	}
	if err := tradedao.Migrate(c.database.DB.WithContext(ctx)); err != nil {
		return fmt.Errorf("migrate trade tables: %w", err)
	}
	if err := marketdao.Migrate(c.database.DB.WithContext(ctx)); err != nil {
		return fmt.Errorf("migrate market tables: %w", err)
	}
	return nil
}

func (c *cliApp) migrateUsers(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := dao.Migrate(c.database.DB.WithContext(ctx)); err != nil {
		return fmt.Errorf("migrate user tables: %w", err)
	}
	return nil
}

func (c *cliApp) CreateUser(ctx context.Context, account *model.User) error {
	if err := c.migrateUsers(ctx); err != nil {
		return err
	}
	conn := c.database.DB.WithContext(ctx)
	// Failed inserts must not print the password hash in SQL logs.
	conn.Logger = logger.Discard
	if err := dao.NewUserDao(conn).Create(ctx, account); err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return fmt.Errorf("user %q already exists", account.Username)
		}
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}
