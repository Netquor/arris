package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/Netquor/arris/internal/config"
	"github.com/Netquor/arris/internal/gateway"
)

// pad right-aligns a label into a fixed column so values line up.
func pad(label string, width int) string {
	if len(label) >= width {
		return label + " "
	}
	return label + strings.Repeat(" ", width-len(label))
}

// printField writes one "label   value" row.
func (a *App) printField(label, value string) {
	fmt.Fprintf(a.stdout, "  %s %s\n", a.s.dim(pad(label, 16)), value)
}

func (a *App) cmdShow(words []string) error {
	section := "summary"
	if len(words) > 0 {
		section = strings.ToLower(words[0])
	}

	switch section {
	case "summary", "status":
		return a.showSummary()
	case "wifi", "wireless":
		return a.showWifi()
	case "session":
		return a.showSession()
	case "config", "configuration":
		return a.showConfig()
	case "registration":
		return a.showRegistration()
	}
	return fmt.Errorf("unknown section %q — try summary, wifi, session, config or registration", section)
}

// showSummary works without a session: the landing page is unauthenticated.
func (a *App) showSummary() error {
	summary, err := a.client.Summary()
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", a.device, err)
	}
	if !summary.Reachable {
		return fmt.Errorf("%s answered, but not with the admin page", a.device)
	}

	loggedIn := a.resume()
	step, complete, _ := a.client.WizardState()

	a.printField("device", a.device)
	if summary.Image != "" {
		a.printField("firmware", summary.Image)
	}
	if summary.Firewall != "" {
		a.printField("firewall", summary.Firewall)
	}
	if complete {
		a.printField("setup wizard", a.s.green("complete"))
	} else {
		a.printField("setup wizard", a.s.yellow(fmt.Sprintf("waiting at step %d", step)))
	}
	if loggedIn {
		a.printField("session", a.s.green("logged in"))
	} else {
		a.printField("session", a.s.dim("not logged in"))
	}

	if len(summary.Groups) > 0 {
		fmt.Fprintln(a.stdout)
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("wi-fi"))
		for _, group := range summary.Groups {
			for i, ssid := range group.SSIDs {
				label := ""
				if i == 0 {
					label = group.Name
				}
				fmt.Fprintf(a.stdout, "    %s %s\n", a.s.dim(pad(label, 18)), ssid)
			}
		}
	}

	if staged, err := a.store.LoadCandidate(); err == nil && !staged.Empty() {
		fmt.Fprintln(a.stdout)
		fmt.Fprintf(a.stdout, "  %s\n", a.s.yellow(fmt.Sprintf(
			"%d staged change(s) waiting — 'arris compare' to review", staged.Len())))
	}
	return nil
}

func (a *App) showWifi() error {
	if err := a.require(); err != nil {
		return err
	}
	states, errs := a.client.WifiAll()

	fmt.Fprintf(a.stdout, "  %s %s %s %s\n",
		a.s.dim(pad("network", 16)),
		a.s.dim(pad("ssid", 24)),
		a.s.dim(pad("security", 32)),
		a.s.dim("radio"))

	for _, n := range gateway.Networks {
		state, ok := states[n.Key]
		if !ok {
			fmt.Fprintf(a.stdout, "  %s %s\n", pad(n.Key, 16), a.s.red(errs[n.Key].Error()))
			continue
		}
		radio := a.s.green("on")
		if !state.Enabled {
			radio = a.s.dim("off")
		}
		fmt.Fprintf(a.stdout, "  %s %s %s %s\n",
			pad(n.Key, 16),
			pad(state.SSID, 24),
			pad(gateway.SecurityLabel(state.Security), 32),
			radio)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d network(s) could not be read", len(errs))
	}
	return nil
}

func (a *App) showSession() error {
	a.printField("device", a.device)

	staged, err := a.store.LoadCandidate()
	if err != nil {
		return err
	}

	if !a.resume() {
		a.printField("session", a.s.dim("not logged in locally"))
	} else {
		alive, err := a.client.Heartbeat()
		if err != nil {
			return err
		}
		if alive {
			a.printField("session", a.s.green("alive and ours"))
		} else {
			a.store.ClearSession()
			a.printField("session", a.s.red("taken over or expired"))
		}
	}

	if staged.Empty() {
		a.printField("staged", a.s.dim("nothing"))
	} else {
		a.printField("staged", a.s.yellow(fmt.Sprintf("%d change(s) in %d network(s)",
			staged.Len(), len(staged.Networks()))))
	}

	state, ok := a.store.LoadSession()
	if !ok || state.SavedAt.IsZero() {
		a.printField("session file", a.s.dim("none"))
	} else {
		a.printField("session file", state.SavedAt.Local().Format("2006-01-02 15:04"))
	}
	return nil
}

func (a *App) showConfig() error {
	saved, err := a.store.LoadSaved()
	if err != nil {
		return err
	}
	candidate, err := a.store.LoadCandidate()
	if err != nil {
		return err
	}

	a.printField("saved file", a.store.SavedPath())
	if saved.Empty() {
		a.printField("saved", a.s.dim("nothing yet — run 'arris save'"))
	} else {
		a.printField("saved", fmt.Sprintf("%d change(s)", saved.Len()))
	}
	if !candidate.Empty() {
		a.printField("staged", a.s.yellow(fmt.Sprintf("%d change(s) not yet committed", candidate.Len())))
	}

	data, err := os.ReadFile(a.store.SavedPath())
	if err != nil || len(data) == 0 {
		return nil
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprint(a.stdout, string(data))
	return nil
}

func (a *App) showRegistration() error {
	if err := a.require(); err != nil {
		return err
	}
	armed, err := a.client.RegistrationArmed()
	if err != nil {
		return err
	}
	if armed {
		a.printField("registration", a.s.yellow("armed — the modal still shows on the summary page"))
		return nil
	}
	a.printField("registration", a.s.green("disabled"))
	return nil
}

// candidateOrErr loads staged changes and explains the empty case.
func (a *App) candidateOrErr() (*config.Config, error) {
	staged, err := a.store.LoadCandidate()
	if err != nil {
		return nil, err
	}
	if staged.Empty() {
		return nil, fmt.Errorf("nothing is staged — 'arris set wifi <network> <field> <value>'")
	}
	return staged, nil
}
