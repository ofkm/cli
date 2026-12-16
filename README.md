# cli

Zero-dependency Go 1.27 CLI library built around struct literals, inline closures, and Go 1.27 generic methods.

```go
var greetCmd = &cli.Command{
	Name:     "greet",
	Synopsis: "Print a greeting",
	Flags: cli.Flags{
		cli.Flag[string]{Name: "greeting", Short: "g", Default: "Hello"},
		cli.Flag[bool]{Name: "loud"},
	},
	Run: func(ctx context.Context, c *cli.Context) error {
		target, _ := c.Arg[string](0)
		if target == "" {
			target = "world"
		}
		msg := fmt.Sprintf("%s, %s!", c.Flag[string]("greeting"), target)
		if c.Flag[bool]("loud") {
			msg = strings.ToUpper(msg)
		}
		c.UI.Output(msg)
		return nil
	},
}

app := &cli.CLI{
	Name:         "mytool",
	Version:      "1.0.0",
	Autocomplete: true,
	Commands:     cli.Commands{greetCmd},
}

code, err := app.Run(context.Background())
```

For struct-bound flags, use `cli.TypedCommand`:

```go
type ServeOpts struct {
	Port int  `flag:"port" short:"p" default:"8080" env:"PORT"`
	TLS  bool `flag:"tls"`
}

var serveCmd = cli.TypedCommand(cli.Command{
	Name:     "serve",
	Synopsis: "Start server",
}, func(ctx context.Context, c *cli.Context, opts ServeOpts) error {
	c.UI.Info(fmt.Sprintf("listening on :%d (tls=%v)", opts.Port, opts.TLS))
	return nil
})
```

## Checks

```sh
just format all
just lint all
just test all
```
