package cli

type (
	// ActionFunc is the inline closure signature executed when a command runs.
	ActionFunc func(c *Context) error

	// CompleteFunc returns dynamic shell completion candidates for a command.
	CompleteFunc func(c *Context, prefix string) []string

	// CommandDef is implemented by *Command and *TypedCommand[F] so both can be
	// composed together in Commands.
	CommandDef interface {
		toCommand() *Command
	}

	// Commands is a slice of CommandDef for composite-literal composition.
	Commands []CommandDef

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

	// TypedCommand defines a CLI command whose flags are derived from struct tags
	// on F and attached to RunContext[F].Opts.
	TypedCommand[F any] struct {
		Name               string
		Synopsis           string
		Usage              string
		Help               string
		Before             ActionFunc
		Run                func(c *RunContext[F]) error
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

func (c *Command) toCommand() *Command {
	return c
}

func (c *TypedCommand[F]) toCommand() *Command {
	if c == nil {
		return nil
	}

	cmd := &Command{
		Name:               c.Name,
		Synopsis:           c.Synopsis,
		Usage:              c.Usage,
		Help:               c.Help,
		Before:             c.Before,
		After:              c.After,
		Complete:           c.Complete,
		Aliases:            c.Aliases,
		Commands:           c.Commands,
		Hidden:             c.Hidden,
		DisableFlagParsing: c.DisableFlagParsing,
		StopAtFirstArg:     c.StopAtFirstArg,
	}

	derived, err := flagsFromStruct[F]()
	if err != nil {
		cmd.Run = func(_ *Context) error {
			return err
		}
		return cmd
	}

	cmd.Flags = append(append(Flags(nil), derived...), c.Flags...)
	if c.Run != nil {
		runFn := c.Run
		cmd.Run = func(ctxVal *Context) error {
			bound, bindErr := bindStruct[F](ctxVal.Flags)
			if bindErr != nil {
				return bindErr
			}
			return runFn(&RunContext[F]{
				Context: ctxVal,
				Opts:    bound,
			})
		}
	}
	return cmd
}
