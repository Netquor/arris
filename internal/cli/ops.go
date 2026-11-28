package cli

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Netquor/arris/internal/gateway"
)

func (a *App) cmdRegistration(words []string) error {
	if len(words) == 0 || !strings.EqualFold(words[0], "decline") {
		return fmt.Errorf("usage: arris registration decline")
	}
	if err := a.require(); err != nil {
		return err
	}
	if err := a.client.DeclineRegistration(); err != nil {
		return err
	}
	a.persist()
	fmt.Fprintf(a.stdout, "  %s\n", a.s.green("registration banner disabled — it will not show again"))
	return nil
}

func (a *App) cmdRestart(words []string) error {
	if len(words) == 0 {
		return fmt.Errorf("usage: arris restart <wifi|router|gateway>")
	}
	target := strings.ToLower(words[0])

	module := ""
	switch target {
	case "wifi", "wireless":
		module, target = gateway.RestartWifi, "wifi"
	case "router":
		module, target = gateway.RestartWifiRoute, "router"
	case "gateway", "modem":
		module, target = gateway.RestartGateway, "gateway"
	default:
		return fmt.Errorf("unknown restart target %q — wifi, router or gateway", target)
	}

	if err := a.require(); err != nil {
		return err
	}

	warning := "restart " + target
	if module == gateway.RestartGateway {
		warning = "restart the whole gateway (the network drops for about two minutes)"
	}
	if err := a.confirm(target, warning); err != nil {
		return err
	}

	if err := a.client.Restart(module); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "  %s\n", a.s.green("restart sent"))

	if module == gateway.RestartGateway {
		a.store.ClearSession()
		a.client.Clear()
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("session dropped with the restart — 'arris login' when it is back"))
		return nil
	}
	a.releaseAfterApply()
	return nil
}

func (a *App) cmdReset(words []string) error {
	if len(words) == 0 {
		return fmt.Errorf("usage: arris reset <wifi|gateway|password>")
	}
	target := strings.ToLower(words[0])

	module, warning := "", ""
	switch target {
	case "wifi":
		module = gateway.RestoreWifi
		warning = "restore the wi-fi settings to factory defaults (every SSID and passphrase you set is lost)"
	case "gateway":
		module = gateway.RestoreGateway
		warning = "restore ALL gateway settings to factory defaults (everything is lost, and the gateway reboots)"
	case "password":
		module = gateway.RestorePassword
		warning = "reset the admin password to the factory default printed on the label"
	default:
		return fmt.Errorf("unknown reset target %q — wifi, gateway or password", target)
	}

	if err := a.require(); err != nil {
		return err
	}

	fmt.Fprintln(a.stdout)
	fmt.Fprintf(a.stdout, "  %s\n", a.s.red("this cannot be undone"))
	fmt.Fprintf(a.stdout, "  %s\n\n", warning)
	if err := a.confirm("reset "+target, "reset "+target); err != nil {
		return err
	}

	if err := a.client.Restore(module); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "  %s\n", a.s.green("reset sent"))

	switch module {
	case gateway.RestoreGateway:
		a.store.ClearSession()
		a.client.Clear()
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("the gateway is rebooting with default settings"))
	case gateway.RestorePassword:
		a.store.ClearSession()
		a.client.Clear()
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("the admin password is the factory default again — set a new one in the UI"))
	default:
		a.releaseAfterApply()
	}
	return nil
}

func (a *App) cmdBackup(words []string) error {
	path := ""
	if len(words) > 0 {
		path = words[0]
	}

	if err := a.require(); err != nil {
		return err
	}
	backup, err := a.client.DownloadBackup()
	if err != nil {
		return err
	}
	a.persist()

	if path == "" {
		path = backup.Name
		if path == "" || path == "backup.cfg" {
			path = fmt.Sprintf("backup-%s.cfg", time.Now().Format("20060102150405"))
		}
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists — choose another path", path)
	}
	if err := os.WriteFile(path, backup.Data, 0o600); err != nil {
		return err
	}

	absolute, _ := filepath.Abs(path)
	fmt.Fprintf(a.stdout, "  %s %s %s\n", a.s.green("saved"), absolute,
		a.s.dim(fmt.Sprintf("%d bytes", len(backup.Data))))
	fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("the archive is encrypted (OpenSSL Salted__); the passphrase is not in the web UI"))
	return nil
}

func (a *App) cmdRestore(words []string) error {
	if len(words) == 0 {
		return fmt.Errorf("usage: arris restore <path-to-backup.cfg>")
	}
	path := words[0]

	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}

	if err := a.require(); err != nil {
		return err
	}

	fmt.Fprintln(a.stdout)
	fmt.Fprintf(a.stdout, "  %s\n", a.s.red("this replaces the entire running configuration, and the gateway restarts"))
	fmt.Fprintf(a.stdout, "  %s\n\n", a.s.dim(fmt.Sprintf("%s (%d bytes)", path, info.Size())))
	if err := a.confirm("restore", "restore this configuration"); err != nil {
		return err
	}

	status, body, err := a.client.UploadRestore(path)
	if err != nil {
		// A real restore tears the connection down before the reply arrives.
		// If the gateway has stopped answering, that is the expected outcome,
		// not a failure.
		if !a.gatewayAnswers() {
			a.store.ClearSession()
			a.client.Clear()
			fmt.Fprintf(a.stdout, "  %s\n", a.s.green("archive delivered"))
			fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("the gateway stopped answering, which is what a restore looks like"))
			fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("it should be back in a minute — 'arris show summary' to check"))
			return nil
		}
		return err
	}

	switch status {
	case http.StatusOK:
		// The endpoint answers 200 for any file it can read, valid archive or
		// not, so this is "received", not "checked".
		a.store.ClearSession()
		a.client.Clear()
		fmt.Fprintf(a.stdout, "  %s\n", a.s.green("archive delivered"))
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("the gateway does not say whether it will use it; a real archive restarts it"))
		fmt.Fprintf(a.stdout, "  %s\n", a.s.dim("'arris show summary' and 'arris show wifi' confirm the result"))
		return nil
	default:
		if body == "" {
			body = "no explanation"
		}
		return fmt.Errorf("the gateway refused the upload: HTTP %d %s", status, body)
	}
}

// gatewayAnswers reports whether the unauthenticated landing page still loads.
// It is how a dropped connection is told apart from a real error.
func (a *App) gatewayAnswers() bool {
	for attempt := 0; attempt < 3; attempt++ {
		if res, err := a.client.GetFollow("/login.php"); err == nil && res.Status == http.StatusOK {
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}
