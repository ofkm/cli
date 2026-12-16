package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

type (
	// ExitError carries an explicit process exit code alongside an optional error.
	ExitError struct {
		Err  error
		Code int
	}

	// CLI is the root command-line application struct.
	CLI struct {
		Name                       string
		Version                    string
		Output                     Output
		State                      any
		HelpWriter                 io.Writer
		ErrorWriter                io.Writer
		Before                     ActionFunc
		Action                     ActionFunc
		After                      ActionFunc
		HelpFunc                   HelpFunc
		Args                       []string
		Flags                      Flags
		Commands                   Commands
		HiddenCommands             []string
		Autocomplete               bool
		AutocompleteNoDefaultFlags bool
	}

	resolvedCommand struct {
		cmd         *Command
		subcommands map[string]*Command
		chain       []*Command
		path        []string
		inherited   Flags
		rest        []string
	}
)

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitError) Unwrap() error {
	return e.Err
}

// Exit creates an ExitError with the given exit code and optional underlying error.
func Exit(code int, err error) error {
	return &ExitError{Code: code, Err: err}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	return 1
}

// Run executes the CLI with the provided context and returns an exit code and error.
func (c *CLI) Run(ctx context.Context) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	args := c.Args
	if args == nil && len(os.Args) > 0 {
		args = os.Args[1:]
	}

	out := c.Output
	if out == nil {
		out = DefaultOutput()
	}

	helpW := c.HelpWriter
	if helpW == nil {
		helpW = os.Stdout
	}
	errW := c.ErrorWriter
	if errW == nil {
		errW = os.Stderr
	}

	if c.Autocomplete && !c.AutocompleteNoDefaultFlags {
		if handled, code, err := c.handleAutocomplete(ctx, args, out, helpW, errW); handled {
			return code, err
		}
	}

	if len(args) > 0 {
		first := args[0]
		if first == "-v" || first == "--version" || (first == "version" && !c.hasTopLevelCommand("version")) {
			if c.Version != "" {
				_, _ = fmt.Fprintln(helpW, c.Version)
				return 0, nil
			}
		}
		if first == "-h" || first == "--help" {
			c.writeRootHelp(helpW)
			return 0, nil
		}
		if first == "help" && !c.hasTopLevelCommand("help") {
			return c.runHelpCommand(args[1:], helpW, errW)
		}
	}

	res := c.resolve(args)

	if res.cmd == nil {
		if c.Action != nil {
			rootCmd := &Command{Run: c.Action}
			return c.execute(ctx, resolvedCommand{
				cmd:       rootCmd,
				chain:     []*Command{rootCmd},
				inherited: c.Flags,
				rest:      args,
			}, out, helpW, errW)
		}
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			_, _ = fmt.Fprintf(errW, "Unknown command %q. Run '%s --help' for usage.\n", args[0], c.appName())
			return 127, nil
		}
		c.writeRootHelp(helpW)
		return 127, nil
	}

	if res.cmd.Run == nil {
		fs := c.buildFlagSet(res.inherited, res.cmd)
		if len(res.rest) > 0 && (res.rest[0] == "-h" || res.rest[0] == "--help") {
			_, _ = fmt.Fprintln(helpW, FormatCommandHelp(c.appName(), res.path, res.cmd, fs, res.subcommands))
			return 0, nil
		}
		if len(res.rest) > 0 && !strings.HasPrefix(res.rest[0], "-") {
			_, _ = fmt.Fprintf(errW, "Unknown subcommand %q for %q.\n\n%s\n",
				res.rest[0], strings.Join(res.path, " "),
				FormatCommandHelp(c.appName(), res.path, res.cmd, fs, res.subcommands))
			return 127, nil
		}
		_, _ = fmt.Fprintln(helpW, FormatCommandHelp(c.appName(), res.path, res.cmd, fs, res.subcommands))
		return 127, nil
	}

	return c.execute(ctx, res, out, helpW, errW)
}

func (c *CLI) appName() string {
	if c.Name != "" {
		return c.Name
	}
	return "cli"
}

func (c *CLI) hasTopLevelCommand(name string) bool {
	for _, def := range c.Commands {
		cmd := unwrapCommand(def)
		if cmd != nil && (cmd.Name == name || slices.Contains(cmd.Aliases, name)) {
			return true
		}
	}
	return false
}

func (c *CLI) buildFlagSet(inherited Flags, cmd *Command) *FlagSet {
	fs := NewFlagSet(inherited...)
	if cmd != nil {
		fs.stopArg = cmd.StopAtFirstArg
		for _, f := range cmd.Flags {
			if f != nil {
				fs.addSpec(f.flagSpec())
			}
		}
	}
	return fs
}

func (c *CLI) execute(
	ctx context.Context,
	res resolvedCommand,
	out Output,
	helpW, errW io.Writer,
) (int, error) {
	cmd := res.cmd
	fs := c.buildFlagSet(res.inherited, cmd)

	var posArgs []string
	if cmd.DisableFlagParsing {
		posArgs = res.rest
	} else {
		if err := fs.Parse(res.rest); err != nil {
			if errors.Is(err, ErrHelp) {
				_, _ = fmt.Fprintln(helpW, FormatCommandHelp(c.appName(), res.path, cmd, fs, res.subcommands))
				return 0, nil
			}
			_, _ = fmt.Fprintf(errW, "Error: %s\n\n%s\n", err, FormatCommandHelp(c.appName(), res.path, cmd, fs, res.subcommands))
			return 2, err
		}
		posArgs = fs.Args()
	}

	cmdCtx := &Context{
		Ctx:         ctx,
		CLI:         c,
		Command:     cmd,
		CommandPath: res.path,
		Output:      out,
		Flags:       fs,
		Args:        posArgs,
		RawArgs:     res.rest,
	}
	if c.State != nil {
		cmdCtx.SetState(c.State)
	}

	var runErr error
	defer func() {
		for i := len(res.chain) - 1; i >= 0; i-- {
			if after := res.chain[i].After; after != nil {
				if afterErr := after(cmdCtx); afterErr != nil && runErr == nil {
					runErr = afterErr
				}
			}
		}
		if c.After != nil {
			if afterErr := c.After(cmdCtx); afterErr != nil && runErr == nil {
				runErr = afterErr
			}
		}
	}()

	if c.Before != nil {
		if err := c.Before(cmdCtx); err != nil {
			runErr = err
			return exitCode(err), err
		}
	}

	for _, node := range res.chain {
		if node.Before != nil {
			if err := node.Before(cmdCtx); err != nil {
				runErr = err
				return exitCode(err), err
			}
		}
	}

	if err := cmd.Run(cmdCtx); err != nil {
		runErr = err
		return exitCode(err), err
	}

	return 0, nil
}

func (c *CLI) runHelpCommand(args []string, helpW, errW io.Writer) (int, error) {
	if len(args) == 0 {
		c.writeRootHelp(helpW)
		return 0, nil
	}
	res := c.resolve(args)
	if res.cmd == nil {
		_, _ = fmt.Fprintf(errW, "Unknown command %q.\n", strings.Join(args, " "))
		return 127, nil
	}
	fs := c.buildFlagSet(res.inherited, res.cmd)
	_, _ = fmt.Fprintln(helpW, FormatCommandHelp(c.appName(), res.path, res.cmd, fs, res.subcommands))
	return 0, nil
}

func (c *CLI) writeRootHelp(w io.Writer) {
	top := c.topLevelCommands()
	hf := c.HelpFunc
	if hf == nil {
		hf = BasicHelpFunc(c.appName())
	}
	text := hf(c.appName(), top)
	if len(c.Flags) > 0 {
		fs := NewFlagSet(c.Flags...)
		if usage := fs.UsageString(); usage != "" {
			text = strings.TrimRight(text, "\n") + "\n\nGlobal options:\n" + usage
		}
	}
	_, _ = fmt.Fprintln(w, strings.TrimRight(text, "\n"))
}

func (c *CLI) topLevelCommands() map[string]*Command {
	out := make(map[string]*Command)
	hidden := make(map[string]bool, len(c.HiddenCommands))
	for _, h := range c.HiddenCommands {
		hidden[h] = true
	}

	for _, def := range c.Commands {
		cmd := unwrapCommand(def)
		if cmd == nil || cmd.Name == "" || hidden[cmd.Name] {
			continue
		}
		if head, _, hasSpace := strings.Cut(cmd.Name, " "); hasSpace {
			if _, exists := out[head]; !exists && !hidden[head] {
				out[head] = &Command{Name: head, Synopsis: cmd.Synopsis}
			}
			continue
		}
		out[cmd.Name] = cmd
	}
	return out
}

func (c *CLI) resolve(args []string) resolvedCommand {
	if len(args) == 0 {
		return resolvedCommand{
			inherited:   c.Flags,
			subcommands: c.topLevelCommands(),
		}
	}

	if matched, ok := c.resolveSpaceDelimited(args); ok {
		return matched
	}

	inherited := append(Flags(nil), c.Flags...)
	curCommands := c.Commands
	var cmd *Command
	var chain []*Command
	var path []string
	i := 0

	for i < len(args) {
		token := args[i]
		if strings.HasPrefix(token, "-") {
			break
		}

		next := lookupCommand(token, curCommands)
		if next == nil {
			if i == 0 {
				if subs := c.spaceSubcommands(token); len(subs) > 0 {
					group := &Command{Name: token}
					return resolvedCommand{
						cmd:         group,
						chain:       []*Command{group},
						path:        []string{token},
						inherited:   inherited,
						rest:        args[1:],
						subcommands: subs,
					}
				}
			}
			break
		}

		if cmd != nil {
			inherited = append(inherited, cmd.Flags...)
		}
		cmd = next
		chain = append(chain, next)
		path = append(path, next.Name)
		curCommands = cmd.Commands
		i++
	}

	if cmd == nil {
		return resolvedCommand{
			inherited:   inherited,
			rest:        args,
			subcommands: c.topLevelCommands(),
		}
	}

	return resolvedCommand{
		cmd:         cmd,
		chain:       chain,
		path:        path,
		inherited:   inherited,
		rest:        args[i:],
		subcommands: collectSubcommands(cmd, c.spaceSubcommands(strings.Join(path, " "))),
	}
}

func (c *CLI) resolveSpaceDelimited(args []string) (resolvedCommand, bool) {
	byName := make(map[string]*Command, len(c.Commands))
	maxTokens := 0
	for _, def := range c.Commands {
		cmd := unwrapCommand(def)
		if cmd == nil || cmd.Name == "" {
			continue
		}
		byName[cmd.Name] = cmd
		if n := len(strings.Fields(cmd.Name)); n > maxTokens {
			maxTokens = n
		}
	}
	if maxTokens > len(args) {
		maxTokens = len(args)
	}

	for n := maxTokens; n >= 2; n-- {
		candidate := strings.Join(args[:n], " ")
		if matched, ok := byName[candidate]; ok {
			return resolvedCommand{
				cmd:         matched,
				chain:       []*Command{matched},
				path:        args[:n],
				inherited:   c.Flags,
				rest:        args[n:],
				subcommands: c.spaceSubcommands(candidate),
			}, true
		}
	}
	return resolvedCommand{}, false
}

func lookupCommand(token string, cmds Commands) *Command {
	for _, def := range cmds {
		cmd := unwrapCommand(def)
		if cmd != nil && cmd.Name == token {
			return cmd
		}
	}
	for _, def := range cmds {
		cmd := unwrapCommand(def)
		if cmd != nil && slices.Contains(cmd.Aliases, token) {
			return cmd
		}
	}
	return nil
}

func (c *CLI) spaceSubcommands(prefix string) map[string]*Command {
	if prefix == "" {
		return nil
	}
	matchPrefix := prefix + " "
	subs := make(map[string]*Command)
	for _, def := range c.Commands {
		cmd := unwrapCommand(def)
		if cmd == nil || !strings.HasPrefix(cmd.Name, matchPrefix) {
			continue
		}
		rem := strings.TrimPrefix(cmd.Name, matchPrefix)
		head, _, _ := strings.Cut(rem, " ")
		if _, exists := subs[head]; !exists {
			subs[head] = cmd
		}
	}
	return subs
}

func collectSubcommands(cmd *Command, extra map[string]*Command) map[string]*Command {
	subs := make(map[string]*Command, len(extra))
	for k, v := range extra {
		if v != nil {
			subs[k] = v
		}
	}
	if cmd != nil {
		for _, def := range cmd.Commands {
			sub := unwrapCommand(def)
			if sub != nil && sub.Name != "" {
				subs[sub.Name] = sub
			}
		}
	}
	return subs
}

func unwrapCommand(def CommandDef) *Command {
	if def == nil {
		return nil
	}
	return def.toCommand()
}
