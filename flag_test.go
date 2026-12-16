package cli_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ofkm/cli"
)

func TestFlagSet_ParsingAndGenerics(t *testing.T) {
	t.Setenv("TEST_CLI_ENV_HOST", "env.example.com")

	fs := cli.NewFlagSet().
		Add(cli.Flag[string]{Name: "host", Env: "TEST_CLI_ENV_HOST", Default: "localhost"}).
		Add(cli.Flag[int]{Name: "port", Short: "p", Default: 8080}).
		Add(cli.Flag[bool]{Name: "verbose", Short: "v"}).
		Add(cli.Flag[bool]{Name: "color", Short: "c", Default: true}).
		Add(cli.Flag[time.Duration]{Name: "timeout", Default: time.Second}).
		Add(cli.Flag[[]string]{Name: "tag", Short: "t"})

	args := []string{
		"-vp", "9000",
		"--no-color",
		"--timeout=2m",
		"-t", "alpha",
		"--tag=beta",
		"pos1",
		"--",
		"--not-a-flag",
	}

	if err := fs.Parse(args); err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	if got, _ := fs.Value[string]("host"); got != "env.example.com" {
		t.Fatalf("host: got %q, want env.example.com", got)
	}
	if got, _ := fs.Value[int]("port"); got != 9000 {
		t.Fatalf("port: got %d, want 9000", got)
	}
	if got, _ := fs.Value[bool]("verbose"); !got {
		t.Fatalf("verbose: expected true")
	}
	if got, _ := fs.Value[bool]("color"); got {
		t.Fatalf("color: expected false via --no-color")
	}
	if got, _ := fs.Value[time.Duration]("timeout"); got != 2*time.Minute {
		t.Fatalf("timeout: got %s, want 2m", got)
	}
	if got, _ := fs.Value[[]string]("tag"); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("tag: got %v, want [alpha beta]", got)
	}
	if got := fs.Args(); !slices.Equal(got, []string{"pos1", "--not-a-flag"}) {
		t.Fatalf("args: got %v, want [pos1 --not-a-flag]", got)
	}
}

func TestFlagSet_ValidationAndHelp(t *testing.T) {
	fs := cli.NewFlagSet(
		cli.Flag[int]{
			Name:     "workers",
			Required: true,
			Validate: func(v int) error {
				if v <= 0 {
					return errors.New("must be positive")
				}
				return nil
			},
		},
	)

	if err := fs.Parse([]string{"--help"}); !errors.Is(err, cli.ErrHelp) {
		t.Fatalf("expected ErrHelp, got %v", err)
	}

	if err := fs.Parse(nil); err == nil || !strings.Contains(err.Error(), "required flag --workers") {
		t.Fatalf("expected required flag error, got %v", err)
	}

	if err := fs.Parse([]string{"--workers", "0"}); err == nil || !strings.Contains(err.Error(), "must be positive") {
		t.Fatalf("expected validation error, got %v", err)
	}

	if err := fs.Parse([]string{"--workers", "4"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v, ok := fs.Value[int]("workers"); !ok || v != 4 {
		t.Fatalf("expected 4/true, got %d/%v", v, ok)
	}
}
