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
	// UI defines the interface for terminal input and output.
	UI interface {
		// Ask prompts the user for input and returns the trimmed response.
		Ask(query string) (string, error)

		// AskSecret prompts the user for sensitive input without echoing keystrokes
		// when reading from a terminal.
		AskSecret(query string) (string, error)

		// Output writes standard command output.
		Output(msg string)

		// Info writes informational output.
		Info(msg string)

		// Error writes error output.
		Error(msg string)

		// Warn writes warning output.
		Warn(msg string)
	}

	// BasicUI is the standard UI implementation backed by io.Reader and io.Writer.
	BasicUI struct {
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

	// ColoredUI wraps a UI and applies ANSI color escape sequences.
	// It automatically disables color when NO_COLOR is set unless ForceColor is true.
	ColoredUI struct {
		UI          UI
		OutputColor Color
		InfoColor   Color
		ErrorColor  Color
		WarnColor   Color
		ForceColor  bool
	}

	// ConcurrentUI wraps any UI to make all calls safe for concurrent use.
	ConcurrentUI struct {
		UI UI
		mu sync.Mutex
	}

	// PrefixedUI wraps a UI and prepends prefixes to each message category.
	PrefixedUI struct {
		UI           UI
		AskPrefix    string
		OutputPrefix string
		InfoPrefix   string
		ErrorPrefix  string
		WarnPrefix   string
	}

	// MockUI is an in-memory UI implementation intended for unit tests.
	MockUI struct {
		InputReader  *bytes.Buffer
		OutputWriter *bytes.Buffer
		ErrorWriter  *bytes.Buffer
		basic        *BasicUI
		once         sync.Once
	}

	// UIWriter adapts a UI output method (such as ui.Info or ui.Output) to an io.Writer,
	// flushing each complete line as a separate call.
	UIWriter struct {
		WriteLine func(string)
		buf       bytes.Buffer
		mu        sync.Mutex
	}
)

// Standard ANSI colors for ColoredUI.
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

// DefaultUI returns a BasicUI wired to os.Stdin, os.Stdout, and os.Stderr.
func DefaultUI() *BasicUI {
	return &BasicUI{
		Reader:      os.Stdin,
		Writer:      os.Stdout,
		ErrorWriter: os.Stderr,
	}
}

func (u *BasicUI) writer() io.Writer {
	if u.Writer != nil {
		return u.Writer
	}
	return os.Stdout
}

func (u *BasicUI) errorWriter() io.Writer {
	if u.ErrorWriter != nil {
		return u.ErrorWriter
	}
	return u.writer()
}

func (u *BasicUI) inputReader() io.Reader {
	if u.Reader != nil {
		return u.Reader
	}
	return os.Stdin
}

func (u *BasicUI) bufferedReader() *bufio.Reader {
	u.once.Do(func() {
		u.reader = bufio.NewReader(u.inputReader())
	})
	return u.reader
}

// Ask prompts the user with query and reads a single line of input.
func (u *BasicUI) Ask(query string) (string, error) {
	return u.ask(query, false)
}

// AskSecret prompts the user with query and reads a single line without echoing
// when backed by a terminal.
func (u *BasicUI) AskSecret(query string) (string, error) {
	return u.ask(query, true)
}

func (u *BasicUI) ask(query string, secret bool) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if query != "" {
		if _, err := fmt.Fprint(u.writer(), query+" "); err != nil {
			return "", err
		}
	}

	if secret {
		if f, ok := u.inputReader().(*os.File); ok {
			line, handled, err := readSecretFromFile(f)
			if handled {
				_, _ = fmt.Fprintln(u.writer())
				return line, err
			}
		}
	}

	line, err := u.bufferedReader().ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if errors.Is(err, io.EOF) && line == "" {
		return "", io.EOF
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// Output writes msg followed by a newline to Writer.
func (u *BasicUI) Output(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	_, _ = fmt.Fprintln(u.writer(), msg)
}

// Info writes msg followed by a newline to Writer.
func (u *BasicUI) Info(msg string) {
	u.Output(msg)
}

// Error writes msg followed by a newline to ErrorWriter.
func (u *BasicUI) Error(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	_, _ = fmt.Fprintln(u.errorWriter(), msg)
}

// Warn writes msg followed by a newline to ErrorWriter.
func (u *BasicUI) Warn(msg string) {
	u.Error(msg)
}

func (u *ColoredUI) base() UI {
	if u.UI != nil {
		return u.UI
	}
	return DefaultUI()
}

func (u *ColoredUI) colorize(msg string, c Color) string {
	if c.Code <= 0 {
		return msg
	}
	if !u.ForceColor && os.Getenv("NO_COLOR") != "" {
		return msg
	}
	if c.Bold {
		return fmt.Sprintf("\033[1;%dm%s\033[0m", c.Code, msg)
	}
	return fmt.Sprintf("\033[%dm%s\033[0m", c.Code, msg)
}

func (u *ColoredUI) Ask(query string) (string, error) {
	return u.base().Ask(u.colorize(query, u.OutputColor))
}

func (u *ColoredUI) AskSecret(query string) (string, error) {
	return u.base().AskSecret(u.colorize(query, u.OutputColor))
}

func (u *ColoredUI) Output(msg string) {
	u.base().Output(u.colorize(msg, u.OutputColor))
}

func (u *ColoredUI) Info(msg string) {
	u.base().Info(u.colorize(msg, u.InfoColor))
}

func (u *ColoredUI) Error(msg string) {
	u.base().Error(u.colorize(msg, u.ErrorColor))
}

func (u *ColoredUI) Warn(msg string) {
	u.base().Warn(u.colorize(msg, u.WarnColor))
}

func (u *ConcurrentUI) Ask(query string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.UI.Ask(query)
}

func (u *ConcurrentUI) AskSecret(query string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.UI.AskSecret(query)
}

func (u *ConcurrentUI) Output(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.UI.Output(msg)
}

func (u *ConcurrentUI) Info(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.UI.Info(msg)
}

func (u *ConcurrentUI) Error(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.UI.Error(msg)
}

func (u *ConcurrentUI) Warn(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.UI.Warn(msg)
}

func (u *PrefixedUI) Ask(query string) (string, error) {
	return u.UI.Ask(u.AskPrefix + query)
}

func (u *PrefixedUI) AskSecret(query string) (string, error) {
	return u.UI.AskSecret(u.AskPrefix + query)
}

func (u *PrefixedUI) Output(msg string) {
	u.UI.Output(u.OutputPrefix + msg)
}

func (u *PrefixedUI) Info(msg string) {
	u.UI.Info(u.InfoPrefix + msg)
}

func (u *PrefixedUI) Error(msg string) {
	u.UI.Error(u.ErrorPrefix + msg)
}

func (u *PrefixedUI) Warn(msg string) {
	u.UI.Warn(u.WarnPrefix + msg)
}

// NewMockUI creates a ready-to-use MockUI with initialized buffers.
func NewMockUI() *MockUI {
	return &MockUI{
		InputReader:  new(bytes.Buffer),
		OutputWriter: new(bytes.Buffer),
		ErrorWriter:  new(bytes.Buffer),
	}
}

func (u *MockUI) init() {
	u.once.Do(func() {
		if u.InputReader == nil {
			u.InputReader = new(bytes.Buffer)
		}
		if u.OutputWriter == nil {
			u.OutputWriter = new(bytes.Buffer)
		}
		if u.ErrorWriter == nil {
			u.ErrorWriter = new(bytes.Buffer)
		}
		u.basic = &BasicUI{
			Reader:      u.InputReader,
			Writer:      u.OutputWriter,
			ErrorWriter: u.ErrorWriter,
		}
	})
}

func (u *MockUI) Ask(query string) (string, error) {
	u.init()
	return u.basic.Ask(query)
}

func (u *MockUI) AskSecret(query string) (string, error) {
	u.init()
	return u.basic.AskSecret(query)
}

func (u *MockUI) Output(msg string) {
	u.init()
	u.basic.Output(msg)
}

func (u *MockUI) Info(msg string) {
	u.init()
	u.basic.Info(msg)
}

func (u *MockUI) Error(msg string) {
	u.init()
	u.basic.Error(msg)
}

func (u *MockUI) Warn(msg string) {
	u.init()
	u.basic.Warn(msg)
}

// Write buffers bytes and forwards each complete newline-terminated line to WriteLine.
func (w *UIWriter) Write(p []byte) (int, error) {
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
func (w *UIWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.WriteLine != nil && w.buf.Len() > 0 {
		w.WriteLine(w.buf.String())
		w.buf.Reset()
	}
}
