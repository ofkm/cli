package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ofkm/cli"
)

type dbConn struct {
	DSN string
}

var (
	migrateCmd = &cli.Command{
		Name:     "migrate",
		Aliases:  []string{"mig"},
		Synopsis: "Run pending database migrations",
		Flags: cli.Flags{
			cli.Flag[bool]{Name: "dry-run", Usage: "print SQL without executing"},
		},
		Run: func(c *cli.Context) error {
			conn, _ := c.State[*dbConn]()
			c.Output.Info(fmt.Sprintf("path=%s dsn=%s dry-run=%v verbose=%v",
				strings.Join(c.CommandPath, "/"),
				conn.DSN,
				c.Flag[bool]("dry-run"),
				c.Flag[bool]("verbose"),
			))
			return nil
		},
	}

	seedCmd = &cli.Command{
		Name:     "seed",
		Synopsis: "Seed sample records",
		Run: func(c *cli.Context) error {
			conn, _ := c.State[*dbConn]()
			c.Output.Info("seeding " + conn.DSN)
			return nil
		},
	}

	dbCmd = &cli.Command{
		Name:     "db",
		Synopsis: "Database operations",
		Flags: cli.Flags{
			cli.Flag[string]{Name: "dsn", Default: "sqlite://local.db", Env: "DATABASE_URL", Usage: "database DSN"},
		},
		Before: func(c *cli.Context) error {
			c.SetState(&dbConn{DSN: c.Flag[string]("dsn")})
			return nil
		},
		After: func(c *cli.Context) error {
			if c.Flag[bool]("verbose") {
				c.Output.Info("closed database connection")
			}
			return nil
		},
		Commands: cli.Commands{
			migrateCmd,
			seedCmd,
		},
	}

	kvPutCmd = &cli.Command{
		Name:     "kv put",
		Synopsis: "Store a key/value pair (space-delimited subcommand)",
		Run: func(c *cli.Context) error {
			key, err := c.Arg[string](0)
			if err != nil {
				return cli.Exit(2, fmt.Errorf("key required: %w", err))
			}
			val, err := c.Arg[string](1)
			if err != nil {
				return cli.Exit(2, fmt.Errorf("value required: %w", err))
			}
			c.Output.Print(key + "=" + val)
			return nil
		},
	}

	loginCmd = &cli.Command{
		Name:     "login",
		Synopsis: "Interactive prompt example using Ask and AskSecret",
		Run: func(c *cli.Context) error {
			user, err := c.Output.Ask("Username:")
			if err != nil {
				return err
			}
			token, err := c.Output.AskSecret("Token:")
			if err != nil {
				return err
			}
			c.Output.Info(fmt.Sprintf("authenticated as %s (token length: %d)", user, len(token)))
			return nil
		},
	}
)

func main() {
	app := &cli.CLI{
		Name:    "subcommands",
		Version: "0.1.0",
		Flags: cli.Flags{
			cli.Flag[bool]{Name: "verbose", Short: "v", Usage: "enable verbose logging"},
		},
		Commands: cli.Commands{
			dbCmd,
			kvPutCmd,
			loginCmd,
		},
	}

	code, err := app.Run(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
