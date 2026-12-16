package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/ofkm/cli"
)

var (
	greetCmd = &cli.Command{
		Name:     "greet",
		Synopsis: "Print a personalized greeting",
		Flags: cli.Flags{
			cli.Flag[string]{Name: "greeting", Short: "g", Default: "Hello", Usage: "greeting word"},
			cli.Flag[int]{
				Name:    "times",
				Short:   "n",
				Default: 1,
				Usage:   "number of times to greet",
				Validate: func(v int) error {
					if v <= 0 {
						return errors.New("must be greater than 0")
					}
					return nil
				},
			},
			cli.Flag[bool]{Name: "loud", Usage: "print in uppercase"},
		},
		Complete: func(_ *cli.Context, _ string) []string {
			return []string{"world", "gopher", "friend"}
		},
		Run: func(c *cli.Context) error {
			target, err := c.Arg[string](0)
			if err != nil {
				target = "world"
			}
			msg := fmt.Sprintf("%s, %s!", c.Flag[string]("greeting"), target)
			if c.Flag[bool]("loud") {
				msg = strings.ToUpper(msg)
			}
			for range c.Flag[int]("times") {
				c.Output.Print(msg)
			}
			return nil
		},
	}

	pingCmd = &cli.Command{
		Name:     "ping",
		Synopsis: "Parse a custom IP address flag and positional count",
		Flags: cli.Flags{
			cli.Flag[netip.Addr]{
				Name:        "addr",
				Short:       "a",
				Placeholder: "<ip>",
				Default:     netip.MustParseAddr("127.0.0.1"),
				Usage:       "target IP address",
				Parse:       netip.ParseAddr,
			},
		},
		Run: func(c *cli.Context) error {
			addr := c.Flag[netip.Addr]("addr")
			count, err := c.Arg[int](0)
			if err != nil {
				count = 1
			}
			c.Output.Info(fmt.Sprintf("pinging %s (%d times)", addr, count))
			return nil
		},
	}
)

func main() {
	app := &cli.CLI{
		Name:         "basic",
		Version:      "0.1.0",
		Autocomplete: true,
		Output: &cli.ColoredOutput{
			InfoColor:  cli.ColorCyan,
			ErrorColor: cli.ColorRed,
			WarnColor:  cli.ColorYellow,
			Output:     cli.DefaultOutput(),
		},
		Commands: cli.Commands{
			greetCmd,
			pingCmd,
		},
	}

	code, err := app.Run(context.Background())
	if err != nil {
		app.Output.Error(err.Error())
	}
	os.Exit(code)
}
