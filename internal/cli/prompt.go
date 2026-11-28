package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// errAborted is returned when the user does not type the confirmation word.
var errAborted = fmt.Errorf("aborted")

// style holds the few escape sequences the output uses. Everything degrades to
// plain text when the output is not a terminal or NO_COLOR is set.
type style struct {
	on bool
}

func newStyle(w io.Writer) style {
	if os.Getenv("NO_COLOR") != "" {
		return style{}
	}
	f, ok := w.(*os.File)
	if !ok {
		return style{}
	}
	return style{on: term.IsTerminal(int(f.Fd()))}
}

func (s style) wrap(code, text string) string {
	if !s.on {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s style) bold(text string) string   { return s.wrap("1", text) }
func (s style) dim(text string) string    { return s.wrap("2", text) }
func (s style) green(text string) string  { return s.wrap("32", text) }
func (s style) yellow(text string) string { return s.wrap("33", text) }
func (s style) red(text string) string    { return s.wrap("31", text) }
func (s style) cyan(text string) string   { return s.wrap("36", text) }

// readLine prints a prompt and reads one line.
func (a *App) readLine(prompt string) (string, error) {
	fmt.Fprint(a.stderr, prompt)
	line, err := a.stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// confirm requires the user to type the exact word. A bare "y" is not enough:
// this is the replace-y/n rule, and it is what makes reset/restore deliberate.
func (a *App) confirm(expected, prompt string) error {
	if !a.tty {
		return fmt.Errorf("%s (no terminal to confirm on; refusing)", expected)
	}
	typed, err := a.readLine(a.s.yellow(fmt.Sprintf("  %s — type %q to continue: ", prompt, expected)))
	if err != nil {
		return errAborted
	}
	if !strings.EqualFold(strings.TrimSpace(typed), expected) {
		return errAborted
	}
	return nil
}

// password returns the admin password: from the environment when set, otherwise
// an echo-free prompt. It is never written to disk.
func (a *App) password() (string, error) {
	if p := os.Getenv("ARRIS_PASSWORD"); p != "" {
		return p, nil
	}
	if !a.tty {
		return "", fmt.Errorf("no admin password: set ARRIS_PASSWORD or run with a terminal")
	}
	fmt.Fprint(a.stderr, "  admin password: ")
	data, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(a.stderr)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// isTerminal reports whether stdin is interactive.
func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
