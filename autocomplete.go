package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Shell identifies a target shell for completion script generation.
type Shell string

const (
	ShellBash Shell = "bash"
	ShellZsh  Shell = "zsh"
	ShellFish Shell = "fish"
)

// CompletionScript returns a pure-Go shell completion script for bash, zsh, or fish
// that calls back into this binary with `-autocomplete-complete`.
func (c *CLI) CompletionScript(shell Shell) (string, error) {
	name := c.appName()
	safeFn := sanitizeShellIdent(name)

	switch shell {
	case ShellBash:
		return fmt.Sprintf(`_%s_completions() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local args=("${COMP_WORDS[@]:1:COMP_CWORD-1}")
  local candidates
  candidates=$("%s" -autocomplete-complete -- "${args[@]}" "$cur" 2>/dev/null)
  COMPREPLY=( $(compgen -W "$candidates" -- "$cur") )
}
complete -F _%s_completions %s
`, safeFn, name, safeFn, name), nil

	case ShellZsh:
		return fmt.Sprintf(`#compdef %s
_%s() {
  local -a candidates
  local cur="${words[CURRENT]}"
  local -a prev=("${words[@]:1:$((CURRENT-2))}")
  candidates=(${(f)"$("%s" -autocomplete-complete -- "${prev[@]}" "$cur" 2>/dev/null)"})
  _describe 'values' candidates
}
compdef _%s %s
`, name, safeFn, name, safeFn, name), nil

	case ShellFish:
		return fmt.Sprintf(`function __%s_complete
  set -l tokens (commandline -opc)
  set -e tokens[1]
  set -l cur (commandline -ct)
  "%s" -autocomplete-complete -- $tokens "$cur" 2>/dev/null
end
complete -c %s -f -a "(__%s_complete)"
`, safeFn, name, name, safeFn), nil

	default:
		return "", fmt.Errorf("unsupported shell %q (supported: bash, zsh, fish)", shell)
	}
}

// Complete computes completion candidates for the given partial command-line words.
// The last element of words is treated as the current prefix being completed.
func (c *CLI) Complete(ctx context.Context, words []string, out Output) []string {
	if len(words) == 0 {
		words = []string{""}
	}
	prefix := words[len(words)-1]
	prev := words[:len(words)-1]

	res := c.resolve(prev)
	cmd, path, inherited, rest, subcommands := res.cmd, res.path, res.inherited, res.rest, res.subcommands

	var candidates []string

	// Complete flag names when prefix starts with '-'.
	if strings.HasPrefix(prefix, "-") {
		fs := c.buildFlagSet(inherited, cmd)
		for _, name := range fs.order {
			spec := fs.specs[name]
			if spec.hidden {
				continue
			}
			longFlag := "--" + spec.name
			if strings.HasPrefix(longFlag, prefix) {
				candidates = append(candidates, longFlag)
			}
			if spec.short != "" && !strings.HasPrefix(prefix, "--") {
				shortFlag := "-" + spec.short
				if strings.HasPrefix(shortFlag, prefix) {
					candidates = append(candidates, shortFlag)
				}
			}
		}
		versionFlag := "--version"
		if cmd == nil && c.Version != "" && strings.HasPrefix(versionFlag, prefix) {
			candidates = append(candidates, versionFlag)
		}
		helpFlag := "--help"
		if strings.HasPrefix(helpFlag, prefix) {
			candidates = append(candidates, helpFlag)
		}
		slices.Sort(candidates)
		return slices.Compact(candidates)
	}

	// Complete subcommand names.
	for _, name := range visibleCommandNames(subcommands) {
		if strings.HasPrefix(name, prefix) {
			candidates = append(candidates, name)
		}
	}

	// Complete dynamic command arguments if the resolved command defines a Complete callback.
	if cmd != nil && cmd.Complete != nil {
		fs := c.buildFlagSet(inherited, cmd)
		_ = fs.Parse(rest)
		cmdCtx := &Context{
			Ctx:         ctx,
			CLI:         c,
			Command:     cmd,
			CommandPath: path,
			Output:      out,
			Flags:       fs,
			Args:        fs.Args(),
			RawArgs:     rest,
		}
		if c.State != nil {
			cmdCtx.SetState(c.State)
		}
		for _, item := range cmd.Complete(cmdCtx, prefix) {
			if strings.HasPrefix(item, prefix) {
				candidates = append(candidates, item)
			}
		}
	}

	slices.Sort(candidates)
	return slices.Compact(candidates)
}

func (c *CLI) handleAutocomplete(ctx context.Context, args []string, out Output, helpW, errW io.Writer) (handled bool, code int, err error) {
	if len(args) == 0 {
		return false, 0, nil
	}

	switch args[0] {
	case "-autocomplete-script", "--autocomplete-script":
		shell := ShellBash
		if len(args) > 1 {
			shell = Shell(strings.ToLower(args[1]))
		}
		script, scriptErr := c.CompletionScript(shell)
		if scriptErr != nil {
			_, _ = fmt.Fprintln(errW, scriptErr)
			return true, 1, scriptErr
		}
		_, _ = fmt.Fprint(helpW, script)
		return true, 0, nil

	case "-autocomplete-complete", "--autocomplete-complete":
		words := args[1:]
		if len(words) > 0 && words[0] == "--" {
			words = words[1:]
		}
		for _, candidate := range c.Complete(ctx, words, out) {
			_, _ = fmt.Fprintln(helpW, candidate)
		}
		return true, 0, nil

	default:
		return false, 0, nil
	}
}

func sanitizeShellIdent(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "cli"
	}
	return b.String()
}
