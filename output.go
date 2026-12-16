package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

type (
	// Output defines the interface for terminal input and output.
	Output interface {
		// Ask prompts the user for input and returns the trimmed response.
		Ask(query string) (string, error)

		// AskSecret prompts the user for sensitive input without echoing keystrokes
		// when reading from a terminal.
		AskSecret(query string) (string, error)

		// Print writes standard command output.
		Print(msg string)

		// Info writes informational output.
		Info(msg string)

		// Error writes error output.
		Error(msg string)

		// Warn writes warning output.
		Warn(msg string)
	}

	// BasicOutput is the standard Output implementation backed by io.Reader and io.Writer.
	BasicOutput struct {
		Reader      io.Reader
		Writer      io.Writer
		ErrorWriter io.Writer
		reader      *bufio.Reader
		once        sync.Once
		mu          sync.Mutex
	}

	// Color represents an ANSI terminal color.
	Color struct {
		Code int
		Bold bool
	}

	// ColoredOutput wraps an Output and applies ANSI color escape sequences.
	// It automatically disables color when NO_COLOR is set unless ForceColor is true.
	ColoredOutput struct {
		Output     Output
		PrintColor Color
		InfoColor  Color
		ErrorColor Color
		WarnColor  Color
		ForceColor bool
	}

	// ConcurrentOutput wraps any Output to make all calls safe for concurrent use.
	ConcurrentOutput struct {
		Output Output
		mu     sync.Mutex
	}

	// PrefixedOutput wraps an Output and prepends prefixes to each message category.
	PrefixedOutput struct {
		Output      Output
		AskPrefix   string
		PrintPrefix string
		InfoPrefix  string
		ErrorPrefix string
		WarnPrefix  string
	}

	// MockOutput is an in-memory Output implementation intended for unit tests.
	MockOutput struct {
		InputReader  *bytes.Buffer
		OutputWriter *bytes.Buffer
		ErrorWriter  *bytes.Buffer
		basic        *BasicOutput
		once         sync.Once
	}

	// OutputWriter adapts an Output method (such as out.Info or out.Print) to an io.Writer,
	// flushing each complete line as a separate call.
	OutputWriter struct {
		WriteLine func(string)
		buf       bytes.Buffer
		mu        sync.Mutex
	}
)

// Standard ANSI colors for ColoredOutput.
var (
	ColorNone    = Color{Code: -1}
	ColorRed     = Color{Code: 31}
	ColorGreen   = Color{Code: 32}
	ColorYellow  = Color{Code: 33}
	ColorBlue    = Color{Code: 34}
	ColorMagenta = Color{Code: 35}
	ColorCyan    = Color{Code: 36}
	ColorGray    = Color{Code: 90}
)

// DefaultOutput returns a BasicOutput wired to os.Stdin, os.Stdout, and os.Stderr.
func DefaultOutput() *BasicOutput {
	return &BasicOutput{
		Reader:      os.Stdin,
		Writer:      os.Stdout,
		ErrorWriter: os.Stderr,
	}
}

func (o *BasicOutput) writer() io.Writer {
	if o.Writer != nil {
		return o.Writer
	}
	return os.Stdout
}

func (o *BasicOutput) errorWriter() io.Writer {
	if o.ErrorWriter != nil {
		return o.ErrorWriter
	}
	return o.writer()
}

func (o *BasicOutput) inputReader() io.Reader {
	if o.Reader != nil {
		return o.Reader
	}
	return os.Stdin
}

func (o *BasicOutput) bufferedReader() *bufio.Reader {
	o.once.Do(func() {
		o.reader = bufio.NewReader(o.inputReader())
	})
	return o.reader
}

// Ask prompts the user with query and reads a single line of input.
func (o *BasicOutput) Ask(query string) (string, error) {
	return o.ask(query, false)
}

// AskSecret prompts the user with query and reads a single line without echoing
// when backed by a terminal.
func (o *BasicOutput) AskSecret(query string) (string, error) {
	return o.ask(query, true)
}

func (o *BasicOutput) ask(query string, secret bool) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if query != "" {
		if _, err := fmt.Fprint(o.writer(), query+" "); err != nil {
			return "", err
		}
	}

	if secret {
		if f, ok := o.inputReader().(*os.File); ok {
			line, handled, err := readSecretFromFile(f)
			if handled {
				_, _ = fmt.Fprintln(o.writer())
				return line, err
			}
		}
	}

	line, err := o.bufferedReader().ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if errors.Is(err, io.EOF) && line == "" {
		return "", io.EOF
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// Print writes msg followed by a newline to Writer.
func (o *BasicOutput) Print(msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, _ = fmt.Fprintln(o.writer(), msg)
}

// Info writes msg followed by a newline to Writer.
func (o *BasicOutput) Info(msg string) {
	o.Print(msg)
}

// Error writes msg followed by a newline to ErrorWriter.
func (o *BasicOutput) Error(msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, _ = fmt.Fprintln(o.errorWriter(), msg)
}

// Warn writes msg followed by a newline to ErrorWriter.
func (o *BasicOutput) Warn(msg string) {
	o.Error(msg)
}

func (o *ColoredOutput) base() Output {
	if o.Output != nil {
		return o.Output
	}
	return DefaultOutput()
}

func (o *ColoredOutput) colorize(msg string, c Color) string {
	if c.Code <= 0 {
		return msg
	}
	if !o.ForceColor && os.Getenv("NO_COLOR") != "" {
		return msg
	}
	if c.Bold {
		return fmt.Sprintf("\033[1;%dm%s\033[0m", c.Code, msg)
	}
	return fmt.Sprintf("\033[%dm%s\033[0m", c.Code, msg)
}

func (o *ColoredOutput) Ask(query string) (string, error) {
	return o.base().Ask(o.colorize(query, o.PrintColor))
}

func (o *ColoredOutput) AskSecret(query string) (string, error) {
	return o.base().AskSecret(o.colorize(query, o.PrintColor))
}

func (o *ColoredOutput) Print(msg string) {
	o.base().Print(o.colorize(msg, o.PrintColor))
}

func (o *ColoredOutput) Info(msg string) {
	o.base().Info(o.colorize(msg, o.InfoColor))
}

func (o *ColoredOutput) Error(msg string) {
	o.base().Error(o.colorize(msg, o.ErrorColor))
}

func (o *ColoredOutput) Warn(msg string) {
	o.base().Warn(o.colorize(msg, o.WarnColor))
}

func (o *ConcurrentOutput) Ask(query string) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.Output.Ask(query)
}

func (o *ConcurrentOutput) AskSecret(query string) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.Output.AskSecret(query)
}

func (o *ConcurrentOutput) Print(msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.Output.Print(msg)
}

func (o *ConcurrentOutput) Info(msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.Output.Info(msg)
}

func (o *ConcurrentOutput) Error(msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.Output.Error(msg)
}

func (o *ConcurrentOutput) Warn(msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.Output.Warn(msg)
}

func (o *PrefixedOutput) Ask(query string) (string, error) {
	return o.Output.Ask(o.AskPrefix + query)
}

func (o *PrefixedOutput) AskSecret(query string) (string, error) {
	return o.Output.AskSecret(o.AskPrefix + query)
}

func (o *PrefixedOutput) Print(msg string) {
	o.Output.Print(o.PrintPrefix + msg)
}

func (o *PrefixedOutput) Info(msg string) {
	o.Output.Info(o.InfoPrefix + msg)
}

func (o *PrefixedOutput) Error(msg string) {
	o.Output.Error(o.ErrorPrefix + msg)
}

func (o *PrefixedOutput) Warn(msg string) {
	o.Output.Warn(o.WarnPrefix + msg)
}

// NewMockOutput creates a ready-to-use MockOutput with initialized buffers.
func NewMockOutput() *MockOutput {
	return &MockOutput{
		InputReader:  new(bytes.Buffer),
		OutputWriter: new(bytes.Buffer),
		ErrorWriter:  new(bytes.Buffer),
	}
}

func (o *MockOutput) init() {
	o.once.Do(func() {
		if o.InputReader == nil {
			o.InputReader = new(bytes.Buffer)
		}
		if o.OutputWriter == nil {
			o.OutputWriter = new(bytes.Buffer)
		}
		if o.ErrorWriter == nil {
			o.ErrorWriter = new(bytes.Buffer)
		}
		o.basic = &BasicOutput{
			Reader:      o.InputReader,
			Writer:      o.OutputWriter,
			ErrorWriter: o.ErrorWriter,
		}
	})
}

func (o *MockOutput) Ask(query string) (string, error) {
	o.init()
	return o.basic.Ask(query)
}

func (o *MockOutput) AskSecret(query string) (string, error) {
	o.init()
	return o.basic.AskSecret(query)
}

func (o *MockOutput) Print(msg string) {
	o.init()
	o.basic.Print(msg)
}

func (o *MockOutput) Info(msg string) {
	o.init()
	o.basic.Info(msg)
}

func (o *MockOutput) Error(msg string) {
	o.init()
	o.basic.Error(msg)
}

func (o *MockOutput) Warn(msg string) {
	o.init()
	o.basic.Warn(msg)
}

// Write buffers bytes and forwards each complete newline-terminated line to WriteLine.
func (w *OutputWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.WriteLine == nil {
		return len(p), nil
	}

	n, err := w.buf.Write(p)
	for {
		line, readErr := w.buf.ReadString('\n')
		if readErr != nil {
			w.buf.WriteString(line)
			break
		}
		w.WriteLine(strings.TrimRight(line, "\r\n"))
	}
	return n, err
}

// Flush sends any remaining buffered data that did not end with a newline.
func (w *OutputWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.WriteLine != nil && w.buf.Len() > 0 {
		w.WriteLine(w.buf.String())
		w.buf.Reset()
	}
}
