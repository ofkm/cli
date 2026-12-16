package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/ofkm/cli"
)

type (
	AppState struct {
		StartedAt time.Time
		Env       string
	}

	ServeOpts struct {
		Host    string        `flag:"host" short:"H" default:"127.0.0.1" usage:"bind address"`
		Tags    []string      `flag:"tag" short:"t" usage:"service tags (repeatable)"`
		Port    int           `flag:"port" short:"p" default:"8080" env:"PORT" usage:"listen port"`
		Timeout time.Duration `flag:"timeout" default:"30s" usage:"request timeout"`
		TLS     bool          `flag:"tls" usage:"enable TLS"`
	}
)

var serveCmd = &cli.TypedCommand[ServeOpts]{
	Name:     "serve",
	Synopsis: "Start a server using struct-bound typed flags",
	Run: func(c *cli.RunContext[ServeOpts]) error {
		if c.Opts.Port <= 0 || c.Opts.Port > 65535 {
			return cli.Exit(2, errors.New("port must be between 1 and 65535"))
		}

		state, _ := c.State[AppState]()
		c.Output.Info(fmt.Sprintf(
			"[%s] starting at %s on %s:%d (tls=%v, timeout=%s, tags=%v)",
			state.Env,
			state.StartedAt.Format(time.Kitchen),
			c.Opts.Host,
			c.Opts.Port,
			c.Opts.TLS,
			c.Opts.Timeout,
			c.Opts.Tags,
		))
		return nil
	},
}

func main() {
	app := &cli.CLI{
		Name:    "typed",
		Version: "0.1.0",
		State: AppState{
			StartedAt: time.Now(),
			Env:       "dev",
		},
		Commands: cli.Commands{serveCmd},
	}

	code, err := app.Run(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
