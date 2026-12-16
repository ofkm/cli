package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ofkm/cli"
)

type (
	AppState struct {
		StartedAt time.Time
	}

	ServeOptions struct {
		Host    string        `flag:"host" short:"H" default:"127.0.0.1" usage:"bind address"`
		Port    int           `flag:"port" short:"p" default:"8080" env:"PORT" usage:"listen port"`
		Timeout time.Duration `flag:"timeout" default:"30s" usage:"request timeout"`
		TLS     bool          `flag:"tls" usage:"enable TLS"`
	}
)

var (
	greetCmd = &cli.Command{
		Name:     "greet",
		Synopsis: "Print a personalized greeting",
		Flags: cli.Flags{
			cli.Flag[string]{Name: "greeting", Short: "g", Default: "Hello", Usage: "greeting word"},
			cli.Flag[int]{Name: "times", Short: "n", Default: 1, Usage: "number of times to greet"},
			cli.Flag[bool]{Name: "loud", Usage: "print in uppercase"},
		},
		Complete: func(_ context.Context, _ *cli.Context, _ string) []string {
			return []string{"world", "gopher", "friend"}
		},
		Run: func(_ context.Context, c *cli.Context) error {
			target, err := c.Arg[string](0)
			if err != nil {
				target = "world"
			}
			msg := fmt.Sprintf("%s, %s!", c.Flag[string]("greeting"), target)
			if c.Flag[bool]("loud") {
				msg = strings.ToUpper(msg)
			}
			for range c.Flag[int]("times") {
				c.UI.Output(msg)
			}
			return nil
		},
	}

	serveCmd = cli.TypedCommand(cli.Command{
		Name:     "serve",
		Synopsis: "Start a demo server using struct-bound typed flags",
	}, func(_ context.Context, c *cli.Context, opts ServeOptions) error {
		state, _ := c.State[AppState]()
		c.UI.Info(fmt.Sprintf("starting at %s on %s:%d (tls=%v, timeout=%s)",
			state.StartedAt.Format(time.Kitchen), opts.Host, opts.Port, opts.TLS, opts.Timeout))
		return nil
	})
)

func main() {
	app := &cli.CLI{
		Name:         "demo",
		Version:      "0.1.0",
		Autocomplete: true,
		State:        AppState{StartedAt: time.Now()},
		UI: &cli.ColoredUI{
			InfoColor:  cli.ColorCyan,
			ErrorColor: cli.ColorRed,
			WarnColor:  cli.ColorYellow,
			UI:         cli.DefaultUI(),
		},
		Commands: cli.Commands{
			greetCmd,
			serveCmd,
		},
	}

	code, err := app.Run(context.Background())
	if err != nil {
		app.UI.Error(err.Error())
	}
	os.Exit(code)
}
