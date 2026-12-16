package cli_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/ofkm/cli"
)

func TestCLI_Autocomplete(t *testing.T) {
	var out bytes.Buffer
	app := &cli.CLI{
		Name:         "mycli",
		Version:      "1.0.0",
		Autocomplete: true,
		HelpWriter:   &out,
		Commands: cli.Commands{
			&cli.Command{
				Name:     "deploy",
				Synopsis: "Deploy a service",
				Flags: cli.Flags{
					cli.Flag[string]{Name: "env", Short: "e"},
					cli.Flag[bool]{Name: "force"},
				},
				Complete: func(_ *cli.Context, _ string) []string {
					return []string{"api", "worker", "web"}
				},
			},
			&cli.Command{Name: "destroy", Synopsis: "Destroy resources"},
			&cli.Command{Name: "status", Synopsis: "Show status"},
		},
	}

	// Top-level subcommand completion
	cands := app.Complete(t.Context(), []string{"d"}, cli.NewMockOutput())
	if !slices.Equal(cands, []string{"deploy", "destroy"}) {
		t.Fatalf("got %v, want [deploy destroy]", cands)
	}

	// Flag completion
	cands = app.Complete(t.Context(), []string{"deploy", "--"}, cli.NewMockOutput())
	if !slices.Equal(cands, []string{"--env", "--force", "--help"}) {
		t.Fatalf("got %v, want [--env --force --help]", cands)
	}

	// Dynamic argument completion
	cands = app.Complete(t.Context(), []string{"deploy", "w"}, cli.NewMockOutput())
	if !slices.Equal(cands, []string{"web", "worker"}) {
		t.Fatalf("got %v, want [web worker]", cands)
	}

	// Built-in completion script generation via CLI flag
	for _, shell := range []string{"bash", "zsh", "fish"} {
		out.Reset()
		app.Args = []string{"-autocomplete-script", shell}
		code, err := app.Run(t.Context())
		if code != 0 || err != nil {
			t.Fatalf("script %s failed: %d %v", shell, code, err)
		}
		if !strings.Contains(out.String(), "-autocomplete-complete") {
			t.Fatalf("expected completion callback in %s script, got:\n%s", shell, out.String())
		}
	}
}
