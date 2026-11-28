package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// cmdConfigure opens an interactive shell over the same verbs, with the staged
// candidate visible in the prompt. It is the "edit, compare, commit, save" loop
// without retyping "arris" every time.
func (a *App) cmdConfigure() error {
	if !a.tty {
		return errors.New("configure needs a terminal (the verbs work without one)")
	}
	if a.inShell {
		return errors.New("already inside configure")
	}

	fmt.Fprintf(a.stdout, "  %s %s\n", a.s.dim("candidate configuration on"), a.s.bold(a.device))
	fmt.Fprintf(a.stdout, "  %s\n\n", a.s.dim("verbs: set · delete · compare · commit · save · discard · show · exit"))

	a.inShell = true
	defer func() { a.inShell = false }()

	for {
		line, err := a.readLine(a.prompt())
		if err != nil {
			if errors.Is(err, io.EOF) {
				fmt.Fprintln(a.stdout)
				return nil
			}
			return err
		}
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}

		switch words[0] {
		case "exit", "quit":
			return nil
		case "help", "?":
			fmt.Fprint(a.stdout, shellHelp())
			continue
		}

		if err := a.dispatch(words); err != nil {
			if errors.Is(err, errAborted) {
				fmt.Fprintln(a.stdout, a.s.dim("  cancelled"))
				continue
			}
			fmt.Fprintln(a.stdout, a.s.red("  "+err.Error()))
		}
	}
}

// prompt reflects whether a candidate is staged, the way a config-mode prompt
// shows [edit].
func (a *App) prompt() string {
	staged, err := a.store.LoadCandidate()
	if err == nil && !staged.Empty() {
		return a.s.yellow("arris[edit]> ")
	}
	return a.s.cyan("arris> ")
}

func shellHelp() string {
	return `  set wifi <network> <field> <value>   stage a change
  delete wifi <network> <field>        unstage a field
  compare                              staged against the running gateway
  commit                               apply, after typing "commit"
  save                                 write the running configuration here
  discard                              drop the candidate
  exit                                 leave the shell (staged work warns)

  anything else runs as a normal command: show wifi, restart wifi, backup <path>
`
}
