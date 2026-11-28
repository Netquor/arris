package cli

import (
	"fmt"
	"strings"

	"github.com/Netquor/arris/internal/config"
	"github.com/Netquor/arris/internal/gateway"
)

// orderedFields lists a staged network's fields in the order they are shown.
var orderedFields = []string{"ssid", "security", "passphrase", "broadcast", "wmm", "enabled"}

// change is one staged field next to its live value.
type change struct {
	network string
	field   string
	from    string
	to      string
	same    bool
}

func (a *App) cmdSet(words []string) error {
	if len(words) < 4 || !strings.EqualFold(words[0], "wifi") {
		return fmt.Errorf("usage: arris set wifi <network> <field> <value>")
	}
	key, field := words[1], words[2]
	value := strings.Join(words[3:], " ")

	net, ok := gateway.NetworkByKey(key)
	if !ok {
		return fmt.Errorf("unknown network %q — try one of: %s", key, networkWords())
	}

	staged, err := a.store.LoadCandidate()
	if err != nil {
		return err
	}
	if staged.Device != "" && staged.Device != a.device {
		return fmt.Errorf("the candidate belongs to %s — 'arris discard' it or use --device", staged.Device)
	}
	if err := staged.Set(net.Key, field, value); err != nil {
		return err
	}
	staged.Device = a.device
	if err := a.store.SaveCandidate(staged); err != nil {
		return err
	}

	shown := value
	if field == "passphrase" {
		shown = "(set)"
	}
	fmt.Fprintf(a.stdout, "  %s wifi %s %s %s\n", a.s.green("staged"), net.Key, field, a.s.bold(shown))
	a.stagedHint(staged)
	return nil
}

func (a *App) cmdDelete(words []string) error {
	if len(words) < 3 || !strings.EqualFold(words[0], "wifi") {
		return fmt.Errorf("usage: arris delete wifi <network> <field>")
	}
	key, field := words[1], words[2]
	if _, ok := gateway.NetworkByKey(key); !ok {
		return fmt.Errorf("unknown network %q — try one of: %s", key, networkWords())
	}

	staged, err := a.store.LoadCandidate()
	if err != nil {
		return err
	}
	if err := staged.Unset(key, field); err != nil {
		return fmt.Errorf("%w (nothing staged for %s %s)", err, key, field)
	}
	if err := a.store.SaveCandidate(staged); err != nil {
		return err
	}

	fmt.Fprintf(a.stdout, "  %s wifi %s %s\n", a.s.dim("unstaged"), key, field)
	if staged.Empty() {
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("candidate is empty"))
	}
	return nil
}

func (a *App) stagedHint(staged *config.Config) {
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim(fmt.Sprintf(
		"%d change(s) staged — 'arris compare' to review, 'arris commit' to apply", staged.Len())))
}

// plan pairs every staged field with what the gateway is running now.
func (a *App) plan(staged *config.Config) ([]change, map[string]gateway.WifiState, error) {
	live := map[string]gateway.WifiState{}
	var changes []change

	for _, key := range staged.Networks() {
		net, ok := gateway.NetworkByKey(key)
		if !ok {
			return nil, nil, fmt.Errorf("staged configuration names an unknown network %q", key)
		}
		state, err := a.client.Wifi(net)
		if err != nil {
			return nil, nil, err
		}
		live[key] = state

		w := staged.Wifi[key]
		for _, field := range orderedFields {
			if !stagedField(w, field) {
				continue
			}
			from := liveField(state, field)
			to := stagedFieldValue(w, field)
			changes = append(changes, change{
				network: key,
				field:   field,
				from:    from,
				to:      to,
				same:    from == to,
			})
		}
	}
	return changes, live, nil
}

func (a *App) printChanges(changes []change) {
	last := ""
	for _, c := range changes {
		if c.network != last {
			fmt.Fprintln(a.stdout)
			fmt.Fprintf(a.stdout, "  %s\n", a.s.bold("wifi "+c.network))
			last = c.network
		}
		if c.same {
			fmt.Fprintf(a.stdout, "    %s %s\n",
				a.s.dim(pad(c.field, 12)), a.s.dim(c.from+"  (already set)"))
			continue
		}
		to := c.to
		if c.field == "passphrase" {
			to = "(new passphrase)"
		}
		fmt.Fprintf(a.stdout, "    %s %s %s %s\n",
			a.s.dim(pad(c.field, 12)), c.from, a.s.dim("->"), a.s.bold(to))
	}
}

func (a *App) cmdCompare() error {
	staged, err := a.candidateOrErr()
	if err != nil {
		return err
	}
	if err := a.require(); err != nil {
		return err
	}
	changes, _, err := a.plan(staged)
	if err != nil {
		return err
	}
	a.printChanges(changes)

	changed := 0
	for _, c := range changes {
		if !c.same {
			changed++
		}
	}
	fmt.Fprintln(a.stdout)
	if changed == 0 {
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("the gateway already matches everything staged — 'arris discard' clears it"))
		return nil
	}
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim(fmt.Sprintf(
		"%d change(s) — 'arris commit' applies them", changed)))
	return nil
}

func (a *App) cmdCommit() error {
	staged, err := a.candidateOrErr()
	if err != nil {
		return err
	}
	if err := a.require(); err != nil {
		return err
	}

	changes, live, err := a.plan(staged)
	if err != nil {
		return err
	}
	a.printChanges(changes)

	pending := 0
	for _, c := range changes {
		if !c.same {
			pending++
		}
	}
	fmt.Fprintln(a.stdout)
	if pending == 0 {
		if err := a.store.SaveCandidate(&config.Config{}); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("nothing to apply — candidate discarded"))
		return nil
	}

	if err := a.confirm("commit", fmt.Sprintf("apply %d change(s) to %s", pending, a.device)); err != nil {
		return err
	}

	applied := 0
	for _, key := range staged.Networks() {
		net, _ := gateway.NetworkByKey(key)
		target := config.Merge(live[key], staged.Wifi[key])
		if err := a.applyWithCaptcha(net, target); err != nil {
			return fmt.Errorf("%s: %w (candidate kept, nothing else was sent)", key, err)
		}

		// Re-read rather than trust the 200: the firmware answers 200 to
		// writes it quietly ignores.
		after, err := a.client.Wifi(net)
		if err != nil {
			return fmt.Errorf("%s applied but could not be verified: %w", key, err)
		}
		if mismatch := verifyApplied(staged.Wifi[key], after); mismatch != "" {
			return fmt.Errorf("%s applied but the gateway reports %s", key, mismatch)
		}

		applied++
		fmt.Fprintf(a.stdout, "  %s wifi %s\n", a.s.green("applied"), key)
	}

	if err := a.store.SaveCandidate(&config.Config{}); err != nil {
		return err
	}

	fmt.Fprintln(a.stdout)
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim(fmt.Sprintf(
		"%d network(s) committed", applied)))
	a.releaseAfterApply()
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("'arris save' keeps a local copy of the running configuration"))
	return nil
}

func (a *App) cmdSave() error {
	if err := a.require(); err != nil {
		return err
	}
	states, errs := a.client.WifiAll()
	if len(errs) > 0 {
		for key, err := range errs {
			fmt.Fprintf(a.stderr, "  %s %s: %v\n", a.s.red("error"), key, err)
		}
		return fmt.Errorf("refusing to save a partial configuration")
	}

	saved := &config.Config{Device: a.device, Wifi: map[string]config.Wifi{}}
	for _, net := range gateway.Networks {
		state := states[net.Key]
		saved.Wifi[net.Key] = config.Wifi{
			SSID:      ptr(state.SSID),
			Security:  ptr(state.Security),
			Broadcast: ptr(state.Broadcast),
			WMM:       ptr(state.WMM),
			Enabled:   ptr(state.Enabled),
		}
	}
	if err := a.store.SaveRunning(saved); err != nil {
		return err
	}
	a.persist()

	fmt.Fprintf(a.stdout, "  %s %s\n", a.s.green("saved"), a.store.SavedPath())
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("passphrases are not included: the gateway never reveals them"))
	return nil
}

func (a *App) cmdDiscard() error {
	staged, err := a.store.LoadCandidate()
	if err != nil {
		return err
	}
	if staged.Empty() {
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("nothing staged"))
		return nil
	}
	count := staged.Len()
	if err := a.store.SaveCandidate(&config.Config{}); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "  %s %d change(s)\n", a.s.dim("discarded"), count)
	return nil
}

// verifyApplied returns a description of the first staged field the gateway did
// not take, or "" when everything matches.
func verifyApplied(staged config.Wifi, after gateway.WifiState) string {
	check := func(name, want, got string) string {
		if want != got {
			return fmt.Sprintf("%s %q (wanted %q)", name, got, want)
		}
		return ""
	}
	if staged.SSID != nil {
		if m := check("ssid", *staged.SSID, after.SSID); m != "" {
			return m
		}
	}
	if staged.Security != nil {
		if m := check("security", *staged.Security, after.Security); m != "" {
			return m
		}
	}
	if staged.Broadcast != nil && *staged.Broadcast != after.Broadcast {
		return "broadcast changed back"
	}
	if staged.WMM != nil && *staged.WMM != after.WMM {
		return "wmm changed back"
	}
	if staged.Enabled != nil && *staged.Enabled != after.Enabled {
		return "radio state changed back"
	}
	return ""
}

func stagedField(w config.Wifi, field string) bool {
	switch field {
	case "ssid":
		return w.SSID != nil
	case "security":
		return w.Security != nil
	case "passphrase":
		return w.Passphrase != nil
	case "broadcast":
		return w.Broadcast != nil
	case "wmm":
		return w.WMM != nil
	case "enabled":
		return w.Enabled != nil
	}
	return false
}

func stagedFieldValue(w config.Wifi, field string) string {
	switch field {
	case "ssid":
		return *w.SSID
	case "security":
		return gateway.SecurityLabel(*w.Security)
	case "passphrase":
		return "(new passphrase)"
	case "broadcast":
		return onOff(*w.Broadcast)
	case "wmm":
		return onOff(*w.WMM)
	case "enabled":
		return onOff(*w.Enabled)
	}
	return ""
}

func liveField(state gateway.WifiState, field string) string {
	switch field {
	case "ssid":
		return state.SSID
	case "security":
		return gateway.SecurityLabel(state.Security)
	case "passphrase":
		return "(stored)"
	case "broadcast":
		return onOff(state.Broadcast)
	case "wmm":
		return onOff(state.WMM)
	case "enabled":
		return onOff(state.Enabled)
	}
	return ""
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

func ptr[T any](v T) *T { return &v }

func networkWords() string {
	words := make([]string, 0, len(gateway.Networks))
	for _, n := range gateway.Networks {
		words = append(words, n.Key)
	}
	return strings.Join(words, ", ")
}
