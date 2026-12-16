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
	Run: func(c *cli.Context) error {
		target, _ := c.Arg[string](0)
		if target == "" {
			target = "world"
		}
		msg := fmt.Sprintf("%s, %s!", c.Flag[string]("greeting"), target)
		if c.Flag[bool]("loud") {
			msg = strings.ToUpper(msg)
		}
		c.Output.Print(msg)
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

For struct-bound flags, use `&cli.TypedCommand[T]{}`:

```go
type ServeOpts struct {
	Port int  `flag:"port" short:"p" default:"8080" env:"PORT"`
	TLS  bool `flag:"tls"`
}

var serveCmd = &cli.TypedCommand[ServeOpts]{
	Name:     "serve",
	Synopsis: "Start server",
	Run: func(c *cli.RunContext[ServeOpts]) error {
		c.Output.Info(fmt.Sprintf("listening on :%d (tls=%v)", c.Opts.Port, c.Opts.TLS))
		return nil
	},
}
```

## Checks

```sh
just format all
just lint all
just test all
```
