package gateway

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// LoginResult describes a successful login.
type LoginResult struct {
	Overtook bool // another session was live and we took it over
	Attempts int
}

// Login authenticates and leaves the client holding a usable session.
//
// The gateway's own replies cannot be trusted: a wrong password and a
// successful login both answer 200, and session_overtake:true means "someone
// else is logged in", not "you are". Every attempt is therefore confirmed with
// an authenticated request.
//
// With force unset, a live session elsewhere yields ErrSessionBusy and is left
// untouched.
func (c *Client) Login(password string, force bool) (LoginResult, error) {
	const attempts = 3

	var lastErr error

	for attempt := 1; attempt <= attempts; attempt++ {
		c.Clear()

		overtook, err := c.attemptLogin(password, force)
		if err == nil {
			return LoginResult{Overtook: overtook, Attempts: attempt}, nil
		}
		lastErr = err

		// Wrong password and "busy" are answers, not transport problems.
		if errors.Is(err, ErrBadPassword) || errors.Is(err, ErrSessionBusy) {
			return LoginResult{}, err
		}
		if attempt == attempts {
			break
		}

		// Right after a change the gateway restarts its services and can
		// blackhole the login request for the better part of a minute.
		wait := 600 * time.Millisecond
		if isTimeout(err) {
			wait = 5 * time.Second
		}
		if c.onRetry != nil {
			c.onRetry(attempt, lastErr)
		}
		time.Sleep(wait * time.Duration(attempt))
	}

	return LoginResult{}, lastErr
}

func (c *Client) attemptLogin(password string, force bool) (bool, error) {
	if _, err := c.GetFollow("/login.php"); err != nil {
		return false, err
	}

	res, err := c.Put("/actionHandler/ajaxSet_login.php", map[string]string{
		"username": "admin",
		"password": password,
	})
	if err != nil {
		return false, err
	}

	switch res.Status {
	case http.StatusConflict: // 409
		return false, ErrBadPassword
	case http.StatusBadRequest: // 400
		return false, fmt.Errorf("login rejected: %s", strings.TrimSpace(res.Text()))
	case http.StatusOK:
	default:
		return false, fmt.Errorf("login failed: HTTP %d", res.Status)
	}

	if overtake, _ := res.JSON()["session_overtake"].(bool); overtake {
		if !force {
			return false, ErrSessionBusy
		}
		if _, err := c.Put("/actionHandler/ajaxSet_SessionActive.php", map[string]bool{
			"session_takeover": true,
		}); err != nil {
			return false, err
		}
		// The takeover reply is the only place the CSRF token is issued.
		if c.Verify() {
			return true, nil
		}
		return false, errors.New("takeover did not produce a usable session")
	}

	if c.Verify() {
		return false, nil
	}
	return false, errors.New("login reply did not authenticate")
}

// Verify sets and returns whether the session is usable right now.
//
// ajax_userbar.php cannot be used for this: it answers 200 with real status
// data even when logged out, because it feeds the pre-login landing page.
// at_a_glance.php is properly gated.
func (c *Client) Verify() bool {
	res, err := c.Get("/at_a_glance.php")
	if err != nil || res.Status != http.StatusOK {
		c.authed = false
		return false
	}
	c.authed = true
	return true
}

// Heartbeat reports whether the session still belongs to us.
//
// 200 means alive, 401 means someone took the session over (or it expired).
// The endpoint rejects requests without X-CSRF-Token, and an empty token would
// also destroy the session, so the client refuses that case instead.
func (c *Client) Heartbeat() (bool, error) {
	res, err := c.Post("/actionHandler/ajaxSet_SessionActive.php", map[string]any{})
	if err != nil {
		return false, err
	}
	switch res.Status {
	case http.StatusOK:
		return true, nil
	case http.StatusUnauthorized:
		c.authed = false
		return false, nil
	default:
		return false, fmt.Errorf("heartbeat returned HTTP %d", res.Status)
	}
}

// Logout ends the session so the browser does not meet the takeover prompt.
func (c *Client) Logout() error {
	if c.csrf == "" {
		c.Clear()
		return nil
	}
	res, err := c.Put("/actionHandler/ajaxSet_logout.php", map[string]any{})
	c.Clear()
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK {
		return fmt.Errorf("logout returned HTTP %d", res.Status)
	}
	return nil
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
