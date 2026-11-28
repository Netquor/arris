package gateway

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Restart targets accepted by the Restart/Restore page.
const (
	RestartWifi      = "wifi"
	RestartWifiRoute = "wifi-router"
	RestartGateway   = "gateway"
)

// Restore targets accepted by the Restart/Restore page.
const (
	RestoreWifi     = "wifi"
	RestoreGateway  = "gateway"
	RestorePassword = "password"
)

// Restart cycles the Wi-Fi radios, the router services, or the whole gateway.
func (c *Client) Restart(module string) error {
	switch module {
	case RestartWifi, RestartWifiRoute, RestartGateway:
	default:
		return fmt.Errorf("unknown restart target %q", module)
	}
	return c.resetRestore("restart", module)
}

// Restore resets settings to factory defaults. RestorePassword puts the admin
// password back to the one printed on the label, which is why the CLI makes you
// type the target out before it will send this.
func (c *Client) Restore(module string) error {
	switch module {
	case RestoreWifi, RestoreGateway, RestorePassword:
	default:
		return fmt.Errorf("unknown restore target %q", module)
	}
	return c.resetRestore("restore", module)
}

// resetRestore is the single endpoint behind every destructive button.
func (c *Client) resetRestore(action, module string) error {
	res, err := c.Put("/actionHandler/ajaxSet_Reset_Restore.php", map[string]string{
		"action": action,
		"module": module,
	})
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK {
		return errStatus(action+" "+module, res)
	}
	return nil
}

// Backup is a downloaded configuration archive.
type Backup struct {
	Name string
	Data []byte
}

// DownloadBackup fetches the encrypted configuration archive.
//
// The envelope is OpenSSL "Salted__" + 8-byte salt + AES-CBC ciphertext; the
// passphrase is not exposed anywhere in the web interface.
func (c *Client) DownloadBackup() (Backup, error) {
	res, err := c.Get("/restore_reboot_download.php")
	if err != nil {
		return Backup{}, err
	}
	if res.Status != http.StatusOK || len(res.Body) == 0 {
		return Backup{}, errStatus("downloading the configuration backup", res)
	}

	name := ""
	if cd := res.Header.Get("Content-Disposition"); cd != "" {
		if m := regexp.MustCompile(`filename="([^"]+)"`).FindStringSubmatch(cd); m != nil {
			name = filepath.Base(m[1])
		}
	}
	if name == "" {
		name = "backup.cfg"
	}
	return Backup{Name: name, Data: res.Body}, nil
}

// UploadRestore sends a configuration archive back to the gateway.
//
// A valid archive replaces the entire running configuration. A bad one is
// answered 409 "Error! Upload failed." without touching anything.
func (c *Client) UploadRestore(path string) (int, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, "", err
	}
	res, err := c.Upload("/restore_reboot_upload.php", &Upload{
		Field: "backup_config",
		Name:  filepath.Base(path),
		Data:  data,
	})
	if err != nil {
		return 0, "", err
	}
	return res.Status, strings.TrimSpace(clean(res.Text())), nil
}
