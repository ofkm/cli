package cli

import "context"

type (
	// ActionFunc is the inline closure signature executed when a command runs.
	ActionFunc func(ctx context.Context, c *Context) error

	// CompleteFunc returns dynamic shell completion candidates for a command.
	CompleteFunc func(ctx context.Context, c *Context, prefix string) []string

	// Commands is a slice of *Command for composite-literal composition.
	Commands []*Command

	// Command defines a CLI command or subcommand group using a struct literal.
	Command struct {
		Name               string
		Synopsis           string
		Usage              string
		Help               string
		Before             ActionFunc
		Run                ActionFunc
		After              ActionFunc
		Complete           CompleteFunc
		Aliases            []string
		Flags              Flags
		Commands           Commands
		Hidden             bool
		DisableFlagParsing bool
		StopAtFirstArg     bool
	}
)

// TypedCommand creates a *Command whose Flags are automatically derived from
// struct tags on F and passed directly as a populated value into fn.
func TypedCommand[F any](base Command, fn func(ctx context.Context, c *Context, flags F) error) *Command {
	derived, err := flagsFromStruct[F]()
	cmd := base
	if err != nil {
		cmd.Run = func(_ context.Context, _ *Context) error {
			return err
		}
		return &cmd
	}
	cmd.Flags = append(append(Flags(nil), derived...), cmd.Flags...)
	cmd.Run = func(ctx context.Context, c *Context) error {
		bound, bindErr := bindStruct[F](c.Flags)
		if bindErr != nil {
			return bindErr
		}
		return fn(ctx, c, bound)
	}
	return &cmd
}
