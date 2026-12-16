package cli_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/ofkm/cli"
)

func TestUI_Implementations(t *testing.T) {
	mock := cli.NewMockUI()
	mock.InputReader.WriteString("alice\nsecret123\n")

	name, err := mock.Ask("Name:")
	if err != nil || name != "alice" {
		t.Fatalf("Ask: got %q/%v, want alice/nil", name, err)
	}

	secret, err := mock.AskSecret("Password:")
	if err != nil || secret != "secret123" {
		t.Fatalf("AskSecret: got %q/%v, want secret123/nil", secret, err)
	}

	prefixed := &cli.PrefixedUI{
		OutputPrefix: "[out] ",
		ErrorPrefix:  "[err] ",
		UI:           mock,
	}
	prefixed.Output("hello")
	prefixed.Error("oops")

	if !strings.Contains(mock.OutputWriter.String(), "[out] hello\n") {
		t.Fatalf("expected prefixed output, got %q", mock.OutputWriter.String())
	}
	if !strings.Contains(mock.ErrorWriter.String(), "[err] oops\n") {
		t.Fatalf("expected prefixed error, got %q", mock.ErrorWriter.String())
	}

	colored := &cli.ColoredUI{
		ErrorColor: cli.ColorRed,
		ForceColor: true,
		UI:         mock,
	}
	colored.Error("danger")
	if !strings.Contains(mock.ErrorWriter.String(), "\033[31mdanger\033[0m\n") {
		t.Fatalf("expected colored error, got %q", mock.ErrorWriter.String())
	}
}

func TestUI_ConcurrentAndWriter(t *testing.T) {
	mock := cli.NewMockUI()
	cui := &cli.ConcurrentUI{UI: mock}

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			cui.Info("line")
		})
	}
	wg.Wait()

	if count := strings.Count(mock.OutputWriter.String(), "line\n"); count != 10 {
		t.Fatalf("expected 10 lines, got %d", count)
	}

	mock.OutputWriter.Reset()
	w := &cli.UIWriter{WriteLine: cui.Output}
	_, _ = w.Write([]byte("part1 "))
	_, _ = w.Write([]byte("part2\nnext"))
	w.Flush()

	want := "part1 part2\nnext\n"
	if mock.OutputWriter.String() != want {
		t.Fatalf("UIWriter got %q, want %q", mock.OutputWriter.String(), want)
	}
}
