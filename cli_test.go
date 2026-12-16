package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/ofkm/cli"
)

func TestCLI_CompositeLiteralAndClosures(t *testing.T) {
	out := cli.NewMockOutput()
	var helpBuf, errBuf bytes.Buffer

	greetCmd := &cli.Command{
		Name:     "greet",
		Synopsis: "Print a greeting",
		Flags: cli.Flags{
			cli.Flag[string]{Name: "greeting", Short: "g", Default: "Hello", Usage: "greeting phrase"},
			cli.Flag[int]{Name: "times", Short: "n", Default: 1, Usage: "repeat count"},
			cli.Flag[bool]{Name: "loud", Usage: "uppercase output"},
		},
		Run: func(c *cli.Context) error {
			greeting := c.Flag[string]("greeting")
			times := c.Flag[int]("times")
			loud := c.Flag[bool]("loud")
			target, err := c.Arg[string](0)
			if err != nil {
				target = "stranger"
			}

			msg := fmt.Sprintf("%s, %s!", greeting, target)
			if loud {
				msg = strings.ToUpper(msg)
			}
			for range times {
				c.Output.Print(msg)
			}
			return nil
		},
	}

	app := &cli.CLI{
		Name:        "greeter",
		Version:     "1.2.3",
		Args:        []string{"greet", "--greeting", "Howdy", "-n", "2", "--loud", "world"},
		Output:      out,
		HelpWriter:  &helpBuf,
		ErrorWriter: &errBuf,
		Commands:    cli.Commands{greetCmd},
	}

	code, err := app.Run(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}

	got := out.OutputWriter.String()
	want := "HOWDY, WORLD!\nHOWDY, WORLD!\n"
	if got != want {
		t.Fatalf("output mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestCLI_NestedAndSpaceDelimitedSubcommands(t *testing.T) {
	t.Run("standalone composed commands with cascading hooks", func(t *testing.T) {
		out := cli.NewMockOutput()
		var events []string

		migrateCmd := &cli.Command{
			Name:     "migrate",
			Synopsis: "Run migrations",
			Aliases:  []string{"mig"},
			Flags: cli.Flags{
				cli.Flag[bool]{Name: "dry-run"},
			},
			Before: func(_ *cli.Context) error {
				events = append(events, "migrate.Before")
				return nil
			},
			Run: func(c *cli.Context) error {
				events = append(events, "migrate.Run")
				c.Output.Print(fmt.Sprintf("path=%s dsn=%s dry=%v",
					strings.Join(c.CommandPath, "/"),
					c.Flag[string]("dsn"),
					c.Flag[bool]("dry-run"),
				))
				return nil
			},
			After: func(_ *cli.Context) error {
				events = append(events, "migrate.After")
				return nil
			},
		}

		dbCmd := &cli.Command{
			Name:     "db",
			Synopsis: "Database operations",
			Flags: cli.Flags{
				cli.Flag[string]{Name: "dsn", Default: "sqlite://mem"},
			},
			Before: func(_ *cli.Context) error {
				events = append(events, "db.Before")
				return nil
			},
			After: func(_ *cli.Context) error {
				events = append(events, "db.After")
				return nil
			},
			Commands: cli.Commands{migrateCmd},
		}

		app := &cli.CLI{
			Name:   "app",
			Args:   []string{"db", "migrate", "--dry-run"},
			Output: out,
			Flags: cli.Flags{
				cli.Flag[bool]{Name: "verbose", Short: "v"},
			},
			Commands: cli.Commands{dbCmd},
		}

		code, err := app.Run(t.Context())
		if err != nil || code != 0 {
			t.Fatalf("expected 0/nil, got %d/%v", code, err)
		}
		want := "path=db/migrate dsn=sqlite://mem dry=true\n"
		if out.OutputWriter.String() != want {
			t.Fatalf("got %q, want %q", out.OutputWriter.String(), want)
		}
		wantEvents := "db.Before,migrate.Before,migrate.Run,migrate.After,db.After"
		if strings.Join(events, ",") != wantEvents {
			t.Fatalf("events mismatch:\ngot:  %s\nwant: %s", strings.Join(events, ","), wantEvents)
		}

		// Alias routing
		out.OutputWriter.Reset()
		app.Args = []string{"db", "mig"}
		code, err = app.Run(t.Context())
		if err != nil || code != 0 {
			t.Fatalf("alias expected 0/nil, got %d/%v", code, err)
		}
		if !strings.Contains(out.OutputWriter.String(), "path=db/migrate") {
			t.Fatalf("expected canonical path in output, got %q", out.OutputWriter.String())
		}
	})

	t.Run("space delimited command names", func(t *testing.T) {
		out := cli.NewMockOutput()
		app := &cli.CLI{
			Name:   "app",
			Args:   []string{"kv", "put", "foo", "bar"},
			Output: out,
			Commands: cli.Commands{
				&cli.Command{
					Name:     "kv put",
					Synopsis: "Write a key",
					Run: func(c *cli.Context) error {
						k, _ := c.Arg[string](0)
						v, _ := c.Arg[string](1)
						c.Output.Print(k + "=" + v)
						return nil
					},
				},
			},
		}

		code, err := app.Run(t.Context())
		if err != nil || code != 0 {
			t.Fatalf("expected 0/nil, got %d/%v", code, err)
		}
		if out.OutputWriter.String() != "foo=bar\n" {
			t.Fatalf("got %q, want %q", out.OutputWriter.String(), "foo=bar\n")
		}
	})
}

func TestCLI_TypedCommandAndState(t *testing.T) {
	type appDeps struct {
		Env string
	}
	type serveOpts struct {
		Host    string        `flag:"host" short:"H" default:"127.0.0.1" usage:"bind address"`
		Port    int           `flag:"port" short:"p" default:"8080" usage:"listen port"`
		Timeout time.Duration `flag:"timeout" default:"5s" usage:"request timeout"`
		TLS     bool          `flag:"tls" usage:"enable TLS"`
	}

	serveCmd := &cli.TypedCommand[serveOpts]{
		Name:     "serve",
		Synopsis: "Start server",
		Run: func(c *cli.RunContext[serveOpts]) error {
			if c.Ctx == nil {
				return errors.New("missing context")
			}
			deps, ok := c.State[*appDeps]()
			if !ok {
				return errors.New("missing deps")
			}
			c.Output.Print(fmt.Sprintf("%s %s:%d tls=%v timeout=%s",
				deps.Env, c.Opts.Host, c.Opts.Port, c.Opts.TLS, c.Opts.Timeout))
			return nil
		},
	}

	out := cli.NewMockOutput()
	app := &cli.CLI{
		Name:     "srv",
		Args:     []string{"serve", "-p", "9090", "--tls", "--timeout=10s"},
		Output:   out,
		State:    &appDeps{Env: "prod"},
		Commands: cli.Commands{serveCmd},
	}

	code, err := app.Run(t.Context())
	if err != nil || code != 0 {
		t.Fatalf("expected 0/nil, got %d/%v", code, err)
	}
	want := "prod 127.0.0.1:9090 tls=true timeout=10s\n"
	if out.OutputWriter.String() != want {
		t.Fatalf("got %q, want %q", out.OutputWriter.String(), want)
	}
}

func TestCLI_HooksAndExitCodes(t *testing.T) {
	type config struct {
		Token string
	}

	var events []string
	out := cli.NewMockOutput()
	sentinel := errors.New("boom")

	app := &cli.CLI{
		Name:   "hooks",
		Args:   []string{"deploy"},
		Output: out,
		Before: func(c *cli.Context) error {
			events = append(events, "cli.Before")
			c.SetState(config{Token: "secret-token"})
			return nil
		},
		After: func(_ *cli.Context) error {
			events = append(events, "cli.After")
			return nil
		},
		Commands: cli.Commands{
			&cli.Command{
				Name: "deploy",
				Before: func(_ *cli.Context) error {
					events = append(events, "cmd.Before")
					return nil
				},
				Run: func(c *cli.Context) error {
					cfg, _ := c.State[config]()
					events = append(events, "cmd.Run:"+cfg.Token)
					return cli.Exit(42, sentinel)
				},
				After: func(_ *cli.Context) error {
					events = append(events, "cmd.After")
					return nil
				},
			},
		},
	}

	code, err := app.Run(t.Context())
	if code != 42 {
		t.Fatalf("expected exit code 42, got %d", code)
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}

	wantEvents := "cli.Before,cmd.Before,cmd.Run:secret-token,cmd.After,cli.After"
	if strings.Join(events, ",") != wantEvents {
		t.Fatalf("events mismatch:\ngot:  %s\nwant: %s", strings.Join(events, ","), wantEvents)
	}
}

func TestCLI_HelpAndVersion(t *testing.T) {
	var helpBuf, errBuf bytes.Buffer

	app := &cli.CLI{
		Name:           "mytool",
		Version:        "0.9.0",
		HelpWriter:     &helpBuf,
		ErrorWriter:    &errBuf,
		HiddenCommands: []string{"secret"},
		Commands: cli.Commands{
			&cli.Command{Name: "alpha", Synopsis: "First command"},
			&cli.Command{Name: "secret", Synopsis: "Hidden command"},
		},
	}

	// Version check
	app.Args = []string{"--version"}
	code, err := app.Run(t.Context())
	if code != 0 || err != nil {
		t.Fatalf("version failed: %d %v", code, err)
	}
	if strings.TrimSpace(helpBuf.String()) != "0.9.0" {
		t.Fatalf("unexpected version output: %q", helpBuf.String())
	}

	// Root help check
	helpBuf.Reset()
	app.Args = []string{"--help"}
	code, err = app.Run(t.Context())
	if code != 0 || err != nil {
		t.Fatalf("help failed: %d %v", code, err)
	}
	helpText := helpBuf.String()
	if !strings.Contains(helpText, "alpha") {
		t.Fatalf("expected alpha in help, got:\n%s", helpText)
	}
	if strings.Contains(helpText, "secret") {
		t.Fatalf("expected hidden command to be omitted from help, got:\n%s", helpText)
	}

	// Subcommand help via `help <cmd>`
	helpBuf.Reset()
	app.Args = []string{"help", "alpha"}
	code, err = app.Run(t.Context())
	if code != 0 || err != nil {
		t.Fatalf("help subcommand failed: %d %v", code, err)
	}
	if !strings.Contains(helpBuf.String(), "First command") {
		t.Fatalf("expected synopsis in subcommand help, got:\n%s", helpBuf.String())
	}
}

func TestCLI_CustomFlagAndGenericArg(t *testing.T) {
	out := cli.NewMockOutput()
	app := &cli.CLI{
		Name:   "nettool",
		Args:   []string{"ping", "--addr", "10.0.0.1", "42"},
		Output: out,
		Commands: cli.Commands{
			&cli.Command{
				Name: "ping",
				Flags: cli.Flags{
					cli.Flag[netip.Addr]{
						Name:  "addr",
						Usage: "IP address",
						Parse: netip.ParseAddr,
					},
				},
				Run: func(c *cli.Context) error {
					addr := c.Flag[netip.Addr]("addr")
					count, err := c.Arg[int](0)
					if err != nil {
						return err
					}
					c.Output.Print(fmt.Sprintf("%s x%d", addr.String(), count))
					return nil
				},
			},
		},
	}

	code, err := app.Run(t.Context())
	if code != 0 || err != nil {
		t.Fatalf("expected 0/nil, got %d/%v", code, err)
	}
	if out.OutputWriter.String() != "10.0.0.1 x42\n" {
		t.Fatalf("got %q, want %q", out.OutputWriter.String(), "10.0.0.1 x42\n")
	}
}
