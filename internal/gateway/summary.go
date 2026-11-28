package gateway

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Summary is what the pre-login landing page discloses: firmware image,
// firewall level and every SSID. It needs no session, so it is also the
// reachability check.
type Summary struct {
	Reachable bool
	Image     string
	Firewall  string
	Groups    []SSIDGroup
}

// SSIDGroup is one Wi-Fi group (Primary Home, Secondary Home, Guest).
type SSIDGroup struct {
	Name  string
	SSIDs []string
}

// Summary fetches the unauthenticated landing page.
//
// The page only exists for anonymous clients, so the request runs on a clean
// cookie jar and the real session is restored afterwards.
func (c *Client) Summary() (Summary, error) {
	res, err := c.withCleanSession(func() (*Response, error) {
		return c.GetFollow("/login.php")
	})
	if err != nil {
		return Summary{}, err
	}

	out := Summary{Reachable: res.Status == http.StatusOK}
	if !out.Reachable {
		return out, nil
	}

	html := res.Text()
	out.Image = valueAfterLabel(html, "Software Image Name:")
	out.Firewall = valueAfterLabel(html, "Firewall Security Level:")

	section := between(html, `id="wifi-status"`, "<!--")
	if section == "" {
		section = html
	}
	groupRE := regexp.MustCompile(`class="readonlyLabel"><u>([^<]+)</u>`)
	ssidRE := regexp.MustCompile(`class="value ssidValue">([^<]+)<`)

	type marker struct {
		at    int
		group string
		ssid  string
	}
	var marks []marker
	for _, m := range groupRE.FindAllStringSubmatchIndex(section, -1) {
		marks = append(marks, marker{at: m[0], group: section[m[2]:m[3]]})
	}
	for _, m := range ssidRE.FindAllStringSubmatchIndex(section, -1) {
		marks = append(marks, marker{at: m[0], ssid: section[m[2]:m[3]]})
	}
	for i := 1; i < len(marks); i++ {
		for j := i; j > 0 && marks[j].at < marks[j-1].at; j-- {
			marks[j], marks[j-1] = marks[j-1], marks[j]
		}
	}
	for _, m := range marks {
		switch {
		case m.group != "":
			out.Groups = append(out.Groups, SSIDGroup{Name: clean(m.group)})
		case m.ssid != "" && len(out.Groups) > 0:
			last := &out.Groups[len(out.Groups)-1]
			last.SSIDs = append(last.SSIDs, clean(m.ssid))
		}
	}
	return out, nil
}

// RegistrationArmed reports whether the Product Registration modal would still
// be shown on the summary page.
//
// The function definition always ships with the page; only the call site
// shows whether it is armed.
func (c *Client) RegistrationArmed() (bool, error) {
	res, err := c.GetFollow("/at_a_glance.php")
	if err != nil {
		return false, err
	}
	if res.Status != http.StatusOK {
		return false, nil
	}
	armed := regexp.MustCompile(`(^|[^a-zA-Z_$])showRegistrationDialog\s*\(\s*\)\s*;`).MatchString(res.Text())
	return armed, nil
}

// DeclineRegistration turns the modal off permanently.
func (c *Client) DeclineRegistration() error {
	res, err := c.Put("/actionHandler/ajaxSet_product_registration.php", map[string]string{
		"status": "registration_declined",
	})
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK {
		return errStatus("declining registration", res)
	}
	armed, err := c.RegistrationArmed()
	if err != nil {
		return err
	}
	if armed {
		return errStatus("declining registration", res)
	}
	return nil
}

// WizardState reports where the setup wizard is parked. 0 with complete=true
// means the gateway is configured and the wizard no longer intercepts.
func (c *Client) WizardState() (step int, complete bool, err error) {
	res, err := c.Get("/")
	if err != nil {
		return 0, false, err
	}
	loc := res.Location
	if !strings.Contains(loc, "wizard_step") {
		return 0, true, nil
	}
	m := regexp.MustCompile(`wizard_step(\d)`).FindStringSubmatch(loc)
	if m == nil {
		return 0, false, nil
	}
	step, _ = strconv.Atoi(m[1])
	return step, false, nil
}

func errStatus(what string, res *Response) error {
	return &StatusError{Op: what, Status: res.Status, Body: trimBody(res.Text())}
}

// valueAfterLabel finds a label on an admin page and returns the value in the
// next class="value" span. The markup puts the label and the value in separate
// spans, often across a line break.
func valueAfterLabel(html, label string) string {
	i := strings.Index(html, label)
	if i < 0 {
		return ""
	}
	return clean(between(html[i:], `class="value">`, "<"))
}

// StatusError is a non-200 answer from the gateway.
type StatusError struct {
	Op     string
	Status int
	Body   string
}

func (e *StatusError) Error() string {
	if e.Body == "" {
		return e.Op + ": HTTP " + strconv.Itoa(e.Status)
	}
	return e.Op + ": HTTP " + strconv.Itoa(e.Status) + " " + e.Body
}
