// Package gateway is a client for the SURFboard web admin interface.
//
// The interface is plain JSON over HTTP, gated by a PHPSESSID cookie and an
// X-CSRF-Token header. Two details matter more than anything else:
//
//   - Every mutating request must carry X-CSRF-Token. A write without it is
//     answered 401 *and* destroys the session server-side, so one careless
//     request logs out every client, including the browser.
//   - The gateway allows a single admin session. Logging in while another is
//     live reports session_overtake and does nothing until you explicitly ask
//     to take over.
package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultDevice is where the gateway lives on a factory LAN.
const DefaultDevice = "http://192.168.0.1"

// ErrNoCSRF is returned instead of sending a write that cannot carry a token.
var ErrNoCSRF = errors.New("write refused: no CSRF token for this session")

// ErrSessionBusy is returned when another admin session holds the gateway and
// the caller did not ask to take it over.
var ErrSessionBusy = errors.New("another admin session is active")

// ErrBadPassword is returned when the gateway rejects the admin password.
var ErrBadPassword = errors.New("wrong admin password")

// Client talks to one gateway.
type Client struct {
	base    string
	http    *http.Client
	cookies map[string]string
	csrf    string
	authed  bool
	verbose bool
	onRetry func(attempt int, err error)
}

// New returns a client for the given base URL (http://host[:port]).
func New(base string) *Client {
	return &Client{
		base:    strings.TrimRight(base, "/"),
		http:    &http.Client{Timeout: 15 * time.Second},
		cookies: map[string]string{},
	}
}

// Verbose makes the client log every request to stderr.
func (c *Client) Verbose(on bool) { c.verbose = on }

// OnRetry is called before the client waits to try a login again, so a caller
// can tell the person why a command seems to hang.
func (c *Client) OnRetry(fn func(attempt int, err error)) { c.onRetry = fn }

// Base is the gateway URL this client is bound to.
func (c *Client) Base() string { return c.base }

// Authenticated reports whether the last verified request succeeded.
func (c *Client) Authenticated() bool { return c.authed }

// Response is the part of an HTTP response the callers care about.
type Response struct {
	Status   int
	Body     []byte
	Header   http.Header
	Location string
}

// Text returns the body as a string.
func (r *Response) Text() string { return string(r.Body) }

// JSON decodes the body, returning nil when it is not JSON.
func (r *Response) JSON() map[string]any {
	trimmed := strings.TrimSpace(string(r.Body))
	if !strings.HasPrefix(trimmed, "{") {
		return nil
	}
	var out map[string]any
	if json.Unmarshal([]byte(trimmed), &out) != nil {
		return nil
	}
	return out
}

// requestOptions keeps the call sites readable.
type requestOptions struct {
	json     any
	upload   *Upload
	noCSRF   bool
	redirect bool // follow redirects instead of reporting them
}

// Upload is one file for a multipart request.
type Upload struct {
	Field string
	Name  string
	Data  []byte
}

// Path returns the temp-directory-safe base name of an upload.
func (u *Upload) Path() string { return filepath.Base(u.Name) }

func (c *Client) do(method, path string, opts requestOptions) (*Response, error) {
	mutating := method != http.MethodGet && method != http.MethodHead

	// A token-less write would cost us the session; refuse before it leaves.
	if mutating && !opts.noCSRF && c.csrf == "" && c.authed {
		return nil, ErrNoCSRF
	}

	var body io.Reader
	contentType := ""

	switch {
	case opts.upload != nil:
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, err := mw.CreateFormFile(opts.upload.Field, opts.upload.Path())
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(opts.upload.Data); err != nil {
			return nil, err
		}
		if err := mw.Close(); err != nil {
			return nil, err
		}
		body = &buf
		contentType = mw.FormDataContentType()
	case opts.json != nil:
		payload, err := json.Marshal(opts.json)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(payload)
		contentType = "application/json"
	}

	url := c.base + path
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "arris-cli/1.0 (+https://github.com/Netquor/arris)")
	req.Header.Set("Accept", "application/json, text/html;q=0.9, */*;q=0.8")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if cookie := c.cookieHeader(); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}

	if c.verbose {
		fmt.Fprintf(os.Stderr, "  %s %s\n", method, path)
	}

	hc := &http.Client{Timeout: c.http.Timeout}
	if !opts.redirect {
		// Report the Location header instead of chasing it; the wizard is
		// detected by where "/" sends an unauthenticated client.
		hc.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	c.absorbCookies(res)
	if rotated := res.Header.Get("X-CSRF-Token"); rotated != "" {
		c.csrf = rotated
	}

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if c.verbose {
		fmt.Fprintf(os.Stderr, "  -> %d %dB\n", res.StatusCode, len(data))
	}

	return &Response{
		Status:   res.StatusCode,
		Body:     data,
		Header:   res.Header,
		Location: res.Header.Get("Location"),
	}, nil
}

// Get performs a read. Reads never modify state, so they are safe to repeat.
func (c *Client) Get(path string) (*Response, error) {
	return c.do(http.MethodGet, path, requestOptions{})
}

// GetFollow reads while following redirects.
func (c *Client) GetFollow(path string) (*Response, error) {
	return c.do(http.MethodGet, path, requestOptions{redirect: true})
}

// Put applies the JSON body with PUT.
func (c *Client) Put(path string, body any) (*Response, error) {
	return c.do(http.MethodPut, path, requestOptions{json: body})
}

// Post applies the JSON body with POST.
func (c *Client) Post(path string, body any) (*Response, error) {
	return c.do(http.MethodPost, path, requestOptions{json: body})
}

// Upload posts one file as multipart/form-data.
func (c *Client) Upload(path string, up *Upload) (*Response, error) {
	return c.do(http.MethodPost, path, requestOptions{upload: up})
}

func (c *Client) cookieHeader() string {
	parts := make([]string, 0, len(c.cookies))
	for k, v := range c.cookies {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "; ")
}

func (c *Client) absorbCookies(res *http.Response) {
	for _, raw := range res.Header.Values("Set-Cookie") {
		pair := raw
		if i := strings.Index(pair, ";"); i >= 0 {
			pair = pair[:i]
		}
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if value == "" || strings.Contains(strings.ToLower(raw), "expires=thu, 01 jan 1970") {
			delete(c.cookies, name)
			continue
		}
		c.cookies[name] = value
	}
}

// withCleanSession runs fn with an empty cookie jar, then restores the session.
// The pre-login landing page only exists for anonymous clients: once
// authenticated, /login.php renders the dashboard instead.
func (c *Client) withCleanSession(fn func() (*Response, error)) (*Response, error) {
	savedCookies, savedCSRF := c.cookies, c.csrf
	c.cookies, c.csrf = map[string]string{}, ""
	defer func() {
		c.cookies, c.csrf = savedCookies, savedCSRF
	}()
	return fn()
}

// Clear drops all session state.
func (c *Client) Clear() {
	c.cookies = map[string]string{}
	c.csrf = ""
	c.authed = false
}

// State is the resumable part of a session.
type State struct {
	Device  string            `json:"device"`
	Cookies map[string]string `json:"cookies"`
	CSRF    string            `json:"csrf"`
	SavedAt time.Time         `json:"saved_at"`
}

// State exports the session so another process can resume it.
func (c *Client) State() State {
	return State{Device: c.base, Cookies: c.cookies, CSRF: c.csrf, SavedAt: time.Now().UTC()}
}

// Import restores a previously exported session. It does not verify it.
func (c *Client) Import(s State) {
	if len(s.Cookies) > 0 {
		c.cookies = s.Cookies
	}
	c.csrf = s.CSRF
	c.authed = false
}
