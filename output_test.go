package cli_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/ofkm/cli"
)

func TestOutput_Implementations(t *testing.T) {
	mock := cli.NewMockOutput()
	mock.InputReader.WriteString("alice\nsecret123\n")

	name, err := mock.Ask("Name:")
	if err != nil || name != "alice" {
		t.Fatalf("Ask: got %q/%v, want alice/nil", name, err)
	}

	secret, err := mock.AskSecret("Password:")
	if err != nil || secret != "secret123" {
		t.Fatalf("AskSecret: got %q/%v, want secret123/nil", secret, err)
	}

	prefixed := &cli.PrefixedOutput{
		PrintPrefix: "[out] ",
		ErrorPrefix: "[err] ",
		Output:      mock,
	}
	prefixed.Print("hello")
	prefixed.Error("oops")

	if !strings.Contains(mock.OutputWriter.String(), "[out] hello\n") {
		t.Fatalf("expected prefixed output, got %q", mock.OutputWriter.String())
	}
	if !strings.Contains(mock.ErrorWriter.String(), "[err] oops\n") {
		t.Fatalf("expected prefixed error, got %q", mock.ErrorWriter.String())
	}

	colored := &cli.ColoredOutput{
		ErrorColor: cli.ColorRed,
		ForceColor: true,
		Output:     mock,
	}
	colored.Error("danger")
	if !strings.Contains(mock.ErrorWriter.String(), "\033[31mdanger\033[0m\n") {
		t.Fatalf("expected colored error, got %q", mock.ErrorWriter.String())
	}
}

func TestOutput_ConcurrentAndWriter(t *testing.T) {
	mock := cli.NewMockOutput()
	cout := &cli.ConcurrentOutput{Output: mock}

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			cout.Info("line")
		})
	}
	wg.Wait()

	if count := strings.Count(mock.OutputWriter.String(), "line\n"); count != 10 {
		t.Fatalf("expected 10 lines, got %d", count)
	}

	mock.OutputWriter.Reset()
	w := &cli.OutputWriter{WriteLine: cout.Print}
	_, _ = w.Write([]byte("part1 "))
	_, _ = w.Write([]byte("part2\nnext"))
	w.Flush()

	want := "part1 part2\nnext\n"
	if mock.OutputWriter.String() != want {
		t.Fatalf("OutputWriter got %q, want %q", mock.OutputWriter.String(), want)
	}
}
