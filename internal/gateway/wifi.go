package gateway

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Network identifies one Wi-Fi network on the gateway.
type Network struct {
	Key   string // the word the CLI uses, e.g. "primary-2g"
	ID    int    // id= on wireless_network_configuration_edit.php
	Group string // Primary Home / Secondary Home / Guest
	Band  string // 2.4 GHz / 5 GHz
}

// Networks is the fixed set of radios this firmware exposes. Ids 5 and 6 are
// dead routes; the guest radios are 7 and 8.
var Networks = []Network{
	{Key: "primary-2g", ID: 1, Group: "Primary Home", Band: "2.4 GHz"},
	{Key: "primary-5g", ID: 2, Group: "Primary Home", Band: "5 GHz"},
	{Key: "secondary-2g", ID: 3, Group: "Secondary Home", Band: "2.4 GHz"},
	{Key: "secondary-5g", ID: 4, Group: "Secondary Home", Band: "5 GHz"},
	{Key: "guest-2g", ID: 7, Group: "Guest", Band: "2.4 GHz"},
	{Key: "guest-5g", ID: 8, Group: "Guest", Band: "5 GHz"},
}

// NetworkByKey resolves a CLI word to a network.
func NetworkByKey(key string) (Network, bool) {
	for _, n := range Networks {
		if n.Key == key {
			return n, true
		}
	}
	return Network{}, false
}

// SecurityModes are the values the security select accepts, in the order the
// firmware lists them.
var SecurityModes = []string{
	"WPA3-Personal",
	"WPA3-Personal-Transition",
	"WPA2-Personal",
	"WPA-WPA2-Personal",
	"None",
}

// SecurityLabels are the human names shown in the UI.
var SecurityLabels = map[string]string{
	"WPA3-Personal":            "WPA3 Personal (AES)",
	"WPA3-Personal-Transition": "WPA2/WPA3 Mixed Personal (AES)",
	"WPA2-Personal":            "WPA2-PSK (AES)",
	"WPA-WPA2-Personal":        "WPA/WPA2-PSK (TKIP/AES)",
	"None":                     "Open (no password)",
}

// WifiState is everything the firmware exposes about one network.
//
// Passphrase is write-only: the page never renders it, so a read always leaves
// it empty and an apply omits the field, which preserves the stored value.
type WifiState struct {
	SSID       string
	Security   string
	Passphrase string
	Broadcast  bool
	WMM        bool
	Enabled    bool
}

// Wifi reads one network's current settings.
func (c *Client) Wifi(n Network) (WifiState, error) {
	// The web server goes briefly unresponsive right after a configuration
	// write, so a timed-out read is worth one more try.
	path := fmt.Sprintf("/wireless_network_configuration_edit.php?id=%d", n.ID)
	res, err := c.Get(path)
	if err != nil {
		time.Sleep(700 * time.Millisecond)
		res, err = c.Get(path)
	}
	if err != nil {
		return WifiState{}, err
	}
	if res.Status != http.StatusOK {
		return WifiState{}, fmt.Errorf("%s: HTTP %d", n.Key, res.Status)
	}

	html := res.Text()
	known, on := radioSwitchState(html, "wireless_network_switch")
	state := WifiState{
		SSID:      clean(inputValue(html, "network_name")),
		Security:  selectedOption(html, "security"),
		Broadcast: checkboxState(html, "broadcastSSID"),
		WMM:       checkboxState(html, "enableWMM"),
		Enabled:   on,
	}
	if !known {
		return WifiState{}, fmt.Errorf("%s: radio switch state not found on the page", n.Key)
	}
	if state.Security == "" {
		return WifiState{}, fmt.Errorf("%s: security mode not found on the page", n.Key)
	}
	return state, nil
}

// WifiAll reads every network. Errors are reported per network so one odd page
// does not hide the rest.
func (c *Client) WifiAll() (map[string]WifiState, map[string]error) {
	states := make(map[string]WifiState, len(Networks))
	errs := map[string]error{}
	for _, n := range Networks {
		state, err := c.Wifi(n)
		if err != nil {
			errs[n.Key] = err
			continue
		}
		states[n.Key] = state
	}
	return states, errs
}

// ApplyWifi writes one network's settings.
//
// The payload mirrors the page's own click_save(): an empty passphrase is left
// out so the stored one survives, which is the only way to change an SSID
// without also resetting the password.
//
// The firmware gates this write behind a captcha, so captcha must carry the
// code the user read from the image (see CaptchaImage). An empty code is sent
// as-is: that is how a caller discovers the requirement, via ErrCaptcha.
func (c *Client) ApplyWifi(n Network, state WifiState, captcha string) error {
	if err := ValidateWifi(state); err != nil {
		return err
	}

	payload := map[string]any{
		"radio_enable":   state.Enabled,
		"ssid":           n.ID,
		"network_name":   state.SSID,
		"security":       state.Security,
		"enable_wmm":     state.WMM,
		"broadcast_ssid": state.Broadcast,
	}
	if state.Passphrase != "" {
		payload["network_password"] = state.Passphrase
	}
	if captcha != "" {
		payload["__captcha"] = captcha
	}

	res, err := c.Put("/actionHandler/ajaxSet_wireless_network_configuration_edit.php", payload)
	if err != nil {
		return err
	}
	switch {
	case res.Status == http.StatusUnauthorized:
		return fmt.Errorf("session rejected while applying %s (did the CSRF token go missing?)", n.Key)
	case res.Status == captchaStatus: // 470
		return ErrCaptcha
	case res.Status != http.StatusOK:
		return fmt.Errorf("%s: apply returned HTTP %d %s", n.Key, res.Status, trimBody(res.Text()))
	}
	return nil
}

// ValidateSSID applies the firmware's SSID limits.
func ValidateSSID(ssid string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("ssid cannot be empty")
	}
	if len(ssid) > 32 {
		return fmt.Errorf("ssid is longer than 32 characters")
	}
	return nil
}

// ValidateWifi applies the firmware's own rules before a request is sent.
func ValidateWifi(state WifiState) error {
	if err := ValidateSSID(state.SSID); err != nil {
		return err
	}
	valid := false
	for _, mode := range SecurityModes {
		if mode == state.Security {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("unknown security mode %q (use one of: %s)", state.Security, strings.Join(SecurityModes, ", "))
	}
	if state.Security != "None" && state.Passphrase != "" {
		if len(state.Passphrase) < 8 || len(state.Passphrase) > 63 {
			return fmt.Errorf("passphrase must be 8 to 63 characters")
		}
	}
	return nil
}

// SecurityLabel is the name the UI shows for a security mode.
func SecurityLabel(mode string) string {
	if label, ok := SecurityLabels[mode]; ok {
		return label
	}
	return mode
}

// ParseSecurity accepts either the firmware value or a short word.
func ParseSecurity(word string) (string, bool) {
	w := strings.ToLower(strings.TrimSpace(word))
	switch w {
	case "wpa3":
		return "WPA3-Personal", true
	case "wpa2", "wpa2-personal":
		return "WPA2-Personal", true
	case "transition", "mixed", "wpa2wpa3", "wpa2-wpa3":
		return "WPA3-Personal-Transition", true
	case "legacy", "wpa-wpa2":
		return "WPA-WPA2-Personal", true
	case "open", "none":
		return "None", true
	}
	for _, mode := range SecurityModes {
		if strings.EqualFold(mode, word) {
			return mode, true
		}
	}
	return "", false
}

func trimBody(s string) string {
	s = clean(s)
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
