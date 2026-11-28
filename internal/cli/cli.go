// Package cli implements the arris command set: verbs, a candidate
// configuration, commit, save, exit.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Netquor/arris/internal/config"
	"github.com/Netquor/arris/internal/gateway"
)

// App is one invocation.
type App struct {
	store   *config.Store
	client  *gateway.Client
	device  string
	stdin   *bufio.Reader
	stdout  io.Writer
	stderr  io.Writer
	s       style
	tty     bool
	verbose bool
	// inShell is set while `configure` is looping.
	inShell bool
	// pw caches the admin password for this invocation, so a command that has
	// to log in twice does not prompt twice.
	pw string
}

// codeError carries a specific process exit code.
type codeError struct {
	code int
	err  error
}

func (e *codeError) Error() string { return e.err.Error() }
func (e *codeError) Unwrap() error { return e.err }

// Exit codes.
const (
	exitOK   = 0
	exitFail = 1
	exitBusy = 2
)

// Run executes one command line and returns the process exit code.
func Run(args []string) int {
	store, err := config.Open()
	if err != nil {
		fmt.Fprintf(os.Stderr, "arris: %v\n", err)
		return exitFail
	}

	device := os.Getenv("ARRIS_DEVICE")
	if device == "" {
		device = gateway.DefaultDevice
	}

	words, globals, err := splitGlobals(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "arris: %v\n", err)
		return exitFail
	}
	if v, ok := globals["device"]; ok && v != "" {
		device = v
	}

	a := &App{
		store:   store,
		client:  gateway.New(device),
		device:  device,
		stdin:   bufio.NewReader(os.Stdin),
		stdout:  os.Stdout,
		stderr:  os.Stderr,
		s:       newStyle(os.Stdout),
		tty:     isTerminal(os.Stdin),
		verbose: globals["verbose"] == "true",
	}
	a.client.Verbose(a.verbose)
	a.client.OnRetry(func(attempt int, err error) {
		fmt.Fprintf(a.stderr, "%s\n", a.s.dim(fmt.Sprintf(
			"  the gateway is still restarting its services (retry %d, %v)", attempt, err)))
	})

	if len(words) == 0 {
		fmt.Fprint(os.Stdout, usage())
		return exitOK
	}

	err = a.dispatch(words)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errAborted):
		fmt.Fprintln(os.Stderr, a.s.dim("  cancelled — nothing changed"))
		return exitFail
	}

	var coded *codeError
	if errors.As(err, &coded) {
		fmt.Fprintln(os.Stderr, a.s.red("  "+coded.err.Error()))
		return coded.code
	}
	fmt.Fprintln(os.Stderr, a.s.red("  "+err.Error()))
	return exitFail
}

// splitGlobals pulls --flags out of the word list. The command set is made of
// words, so there are only two: --device and --verbose.
func splitGlobals(args []string) (words []string, globals map[string]string, err error) {
	globals = map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
			continue
		}
		name := strings.TrimPrefix(arg, "--")
		if eq := strings.Index(name, "="); eq >= 0 {
			globals[name[:eq]] = name[eq+1:]
			continue
		}
		switch name {
		case "verbose":
			globals[name] = "true"
		case "device":
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--device needs an address")
			}
			i++
			globals[name] = args[i]
		case "help":
			globals["help"] = "true"
		default:
			return nil, nil, fmt.Errorf("unknown flag --%s (commands are words; see 'arris help')", name)
		}
	}
	return words, globals, nil
}

func (a *App) dispatch(words []string) error {
	verb := words[0]
	rest := words[1:]

	switch verb {
	case "help", "?":
		fmt.Fprint(a.stdout, usage())
		return nil
	case "version":
		fmt.Fprintf(a.stdout, "arris %s\n", Version)
		return nil

	case "login":
		force := len(rest) > 0 && strings.EqualFold(rest[0], "force")
		return a.cmdLogin(force)
	case "logout":
		return a.cmdLogout()
	case "exit", "quit":
		return a.cmdExit()
	case "heartbeat":
		return a.cmdHeartbeat()
	case "captcha":
		return a.cmdCaptcha(rest)
	case "configure":
		return a.cmdConfigure()

	case "show":
		return a.cmdShow(rest)

	case "set":
		return a.cmdSet(rest)
	case "delete", "remove":
		return a.cmdDelete(rest)
	case "compare", "diff":
		return a.cmdCompare()
	case "commit":
		return a.cmdCommit()
	case "save":
		return a.cmdSave()
	case "discard":
		return a.cmdDiscard()

	case "registration":
		return a.cmdRegistration(rest)

	case "restart":
		return a.cmdRestart(rest)
	case "reset":
		return a.cmdReset(rest)

	case "backup":
		return a.cmdBackup(rest)
	case "restore":
		return a.cmdRestore(rest)
	}

	return fmt.Errorf("unknown verb %q — run 'arris help'", verb)
}

// -- session ---------------------------------------------------------------

// resume attaches a stored session for this device, if it is still good.
func (a *App) resume() bool {
	state, ok := a.store.LoadSession()
	if !ok || state.Device != a.device {
		return false
	}
	a.client.Import(state)
	if !a.client.Verify() {
		a.store.ClearSession()
		return false
	}
	return true
}

func (a *App) persist() {
	if err := a.store.SaveSession(a.client.State()); err != nil {
		fmt.Fprintln(a.stderr, a.s.dim("  could not save the session: "+err.Error()))
	}
}

// require guarantees a usable session, logging in when needed.
func (a *App) require() error {
	if a.resume() {
		return nil
	}
	return a.login(false)
}

// releaseAfterApply ends the session the change just left behind.
//
// A Wi-Fi or router write restarts services a few seconds later. That kills the
// web session, but the gateway keeps counting it as active, and a login then
// answers session_overtake forever. Logging out is not enough: the session is
// already dead by the time the reply arrives, so the logout is a no-op.
//
// If the session is still alive, a plain logout is enough and it clears the
// active-session record for real. If the restart already killed it, the logout
// would be a no-op, so the client takes the stale session over and logs out
// again — a session this client held itself a moment earlier.
func (a *App) releaseAfterApply() {
	closed := false
	if alive, err := a.client.Heartbeat(); err == nil && alive {
		closed = a.client.Logout() == nil
	}
	if !closed {
		if a.pw == "" {
			if password, err := a.password(); err == nil {
				a.pw = password
			}
		}
		if a.pw != "" {
			if _, err := a.client.Login(a.pw, true); err == nil {
				a.client.Logout()
			}
		}
	}
	a.store.ClearSession()
	a.client.Clear()
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("session closed — the change restarts gateway services"))
}

func (a *App) login(force bool) error {
	if a.pw == "" {
		password, err := a.password()
		if err != nil {
			return err
		}
		a.pw = password
	}

	res, err := a.client.Login(a.pw, force)
	switch {
	case errors.Is(err, gateway.ErrSessionBusy):
		return &codeError{code: exitBusy, err: errors.New(
			"another admin session is active — 'arris login force' takes it over")}
	case errors.Is(err, gateway.ErrBadPassword):
		return errors.New("login failed: wrong admin password")
	case err != nil:
		return err
	}

	a.persist()

	note := ""
	if res.Overtook {
		note = " (took over an active session)"
	}
	fmt.Fprintf(a.stdout, "  %s%s\n", a.s.green("logged in"), a.s.dim(note))
	return nil
}

func (a *App) cmdLogin(force bool) error {
	// A forced login should still take over when we already hold the session.
	if !force && a.resume() {
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("already logged in"))
		return nil
	}
	return a.login(force)
}

func (a *App) cmdHeartbeat() error {
	if !a.resume() {
		return &codeError{code: exitBusy, err: errors.New(
			"no session on this machine — run 'arris login'")}
	}
	alive, err := a.client.Heartbeat()
	if err != nil {
		return err
	}
	a.persist()
	if !alive {
		a.store.ClearSession()
		fmt.Fprintf(a.stdout, "  %s\n", a.s.red("session gone — someone took it over, or it expired"))
		return &codeError{code: exitBusy, err: errors.New("session no longer ours")}
	}
	fmt.Fprintf(a.stdout, "  %s\n", a.s.green("session alive"))
	return nil
}

// cmdLogout ends the session and leaves the staged configuration alone.
func (a *App) cmdLogout() error {
	if !a.resume() {
		if err := a.store.ClearSession(); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("not logged in"))
		return nil
	}
	if err := a.client.Logout(); err != nil {
		return err
	}
	if err := a.store.ClearSession(); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("logged out"))
	return nil
}

func (a *App) cmdExit() error {
	staged, err := a.store.LoadCandidate()
	if err != nil {
		return err
	}
	if !staged.Empty() {
		fmt.Fprintf(a.stdout, "  %s\n", a.s.yellow(fmt.Sprintf(
			"%d staged change(s) will be lost — 'arris commit' applies them", staged.Len())))
		if err := a.confirm("discard", "discard the staged configuration"); err != nil {
			return err
		}
		if err := a.store.SaveCandidate(&config.Config{}); err != nil {
			return err
		}
	}

	if a.resume() {
		if err := a.client.Logout(); err != nil {
			return err
		}
		if err := a.store.ClearSession(); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("logged out"))
		return nil
	}

	if err := a.store.ClearSession(); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("not logged in"))
	return nil
}

func usage() string {
	return `arris — drive an ARRIS SURFboard gateway from a terminal

usage
  arris <verb> [words]

operational
  show summary            device, firmware, firewall, wizard and network names
  show wifi               per-network ssid, security and radio state
  show session            session state and anything staged
  show config             the configuration saved on this machine
  show registration       whether the product-registration banner is armed
  heartbeat               is the session still ours?
  captcha [network]       print the captcha code and image for a wi-fi change
  backup <path>           download the encrypted configuration archive
  restore <path>          send an archive back  (asks for the word back)
  restart <target>        wifi | router | gateway      (asks for the word back)
  reset <target>          wifi | gateway | password    (asks for the word back)

session
  login [force]           log in; "force" takes over a session held elsewhere
  logout                  end the session
  exit                    end the session and leave

configuration
  set wifi <network> <field> <value>
  delete wifi <network> <field>
  compare                 staged changes against the running gateway
  commit                  apply staged changes  (asks for the word back)
  save                    write the running configuration to this machine
  discard                 drop staged changes
  configure               interactive shell with a staged candidate

notes
  A wi-fi change is captcha-gated. The code is read from the gateway's own
  audio-captcha endpoint; if that fails, the image is opened and the code is
  asked for. Either way it is shown before it is sent.
  Applying a change restarts gateway services, which drops the admin session:
  commit ends it for you, and the next command logs in again (the gateway can
  take up to a minute to settle, so a login may pause and retry).

networks
  primary-2g   primary-5g   secondary-2g   secondary-5g   guest-2g   guest-5g

fields
  ssid         security     passphrase     broadcast      wmm        enabled

examples
  arris set wifi primary-2g ssid HomeNet
  arris set wifi primary-5g passphrase correct-horse-battery
  arris set wifi guest-2g enabled off
  arris compare
  arris commit
  arris save
  arris exit

environment
  ARRIS_DEVICE            gateway address (default http://192.168.0.1)
  ARRIS_PASSWORD          admin password (otherwise prompted, never stored)
  NO_COLOR                disable colour

exit codes
  0 done   1 error   2 another session is active
`
}
