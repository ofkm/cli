package cli

import (
	"fmt"
	"slices"
	"strings"
)

// HelpFunc generates the help text for a set of commands.
type HelpFunc func(appName string, commands map[string]*Command) string

// BasicHelpFunc returns the default HelpFunc for rendering top-level CLI usage.
func BasicHelpFunc(appName string) HelpFunc {
	return func(_ string, commands map[string]*Command) string {
		var b strings.Builder
		fmt.Fprintf(&b, "Usage: %s [--version] [--help] <command> [<args>]\n", appName)

		visible := visibleCommandNames(commands)
		if len(visible) > 0 {
			b.WriteString("\nAvailable commands are:\n")
			writeCommandList(&b, visible, commands)
		}
		return b.String()
	}
}

// FormatCommandHelp generates clean, aligned help text for a specific command.
func FormatCommandHelp(appName string, path []string, cmd *Command, fs *FlagSet, subcommands map[string]*Command) string {
	if cmd != nil && cmd.Help != "" {
		return strings.TrimSpace(cmd.Help)
	}

	var b strings.Builder
	fullCmd := appName
	if len(path) > 0 {
		fullCmd = appName + " " + strings.Join(path, " ")
	}

	if cmd != nil && cmd.Usage != "" {
		fmt.Fprintf(&b, "Usage: %s\n", cmd.Usage)
	} else {
		usage := fullCmd
		if fs != nil && len(fs.order) > 0 {
			usage += " [options]"
		}
		if len(visibleCommandNames(subcommands)) > 0 {
			usage += " <subcommand> [args]"
		}
		fmt.Fprintf(&b, "Usage: %s\n", usage)
	}

	if cmd != nil && cmd.Synopsis != "" {
		fmt.Fprintf(&b, "\n  %s\n", cmd.Synopsis)
	}

	if cmd != nil && len(cmd.Aliases) > 0 {
		fmt.Fprintf(&b, "\nAliases:\n  %s\n", strings.Join(cmd.Aliases, ", "))
	}

	visible := visibleCommandNames(subcommands)
	if len(visible) > 0 {
		b.WriteString("\nSubcommands:\n")
		writeCommandList(&b, visible, subcommands)
	}

	if fs != nil {
		if flagsText := fs.UsageString(); flagsText != "" {
			b.WriteString("\nOptions:\n")
			b.WriteString(flagsText)
			b.WriteByte('\n')
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

func visibleCommandNames(commands map[string]*Command) []string {
	var names []string
	for name, cmd := range commands {
		if cmd == nil || cmd.Hidden {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func writeCommandList(b *strings.Builder, names []string, commands map[string]*Command) {
	maxLen := 0
	for _, name := range names {
		if len(name) > maxLen {
			maxLen = len(name)
		}
	}

	for _, name := range names {
		cmd := commands[name]
		padding := strings.Repeat(" ", maxLen-len(name)+4)
		fmt.Fprintf(b, "    %s%s%s\n", name, padding, cmd.Synopsis)
	}
}
