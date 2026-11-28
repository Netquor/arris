package gateway

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The firmware guards Wi-Fi writes with a captcha, and apart from the image it
// ships an audio form of the same code (the "speak it" button) that the page
// decrypts locally. That path is what this client uses: the code never has to
// be read off a picture, which keeps `commit` usable from a terminal.
//
// The page embeds the key material for the audio form in speakCaptcha():
//
//	key = sjclPbkdf2(pwd, "<salt>", 1000, 128)
//	captchaStr = sjclCCMdecrypt(key, <hex from purecaptcha_txt.php>, "<nonce>", "ARRIS", 128)
//
// pwd is the millisecond timestamp the client chose and sent as ?pwd=.

var (
	captchaSaltRe  = regexp.MustCompile(`sjclPbkdf2\(\s*pwd,\s*"([0-9a-fA-F]+)"`)
	captchaNonceRe = regexp.MustCompile(`sjclCCMdecrypt\(\s*key,\s*captchaStr,\s*"([0-9a-fA-F]+)"`)
)

// ErrCaptcha means the gateway wants a captcha code for this write.
var ErrCaptcha = fmt.Errorf("the gateway wants a captcha for this change")

// captchaStatus is the firmware's "wrong or missing captcha" answer.
const captchaStatus = 470

// CaptchaCode asks the gateway for the code tied to one network's edit page.
//
// The page load is part of the protocol: it is what binds the salt, nonce and
// code to this session, so it happens on every call.
func (c *Client) CaptchaCode(n Network) (string, error) {
	page, err := c.Get(fmt.Sprintf("/wireless_network_configuration_edit.php?id=%d", n.ID))
	if err != nil {
		return "", err
	}
	if page.Status != http.StatusOK {
		return "", fmt.Errorf("captcha: edit page returned HTTP %d", page.Status)
	}

	html := page.Text()
	saltHex := firstGroup(captchaSaltRe, html)
	nonceHex := firstGroup(captchaNonceRe, html)
	if saltHex == "" || nonceHex == "" {
		return "", fmt.Errorf("captcha: this firmware does not publish the audio code")
	}

	pwd := strconv.FormatInt(time.Now().UnixMilli(), 10)
	res, err := c.Get("/purecaptcha_txt.php?pwd=" + pwd)
	if err != nil {
		return "", err
	}
	if res.Status != http.StatusOK {
		return "", fmt.Errorf("captcha: code endpoint returned HTTP %d", res.Status)
	}

	blob, err := hex.DecodeString(strings.TrimSpace(res.Text()))
	if err != nil {
		return "", fmt.Errorf("captcha: code is not hex")
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return "", err
	}
	nonce, err := hex.DecodeString(nonceHex)
	if err != nil {
		return "", err
	}

	key, err := pbkdf2.Key(sha256.New, pwd, salt, 1000, 16)
	if err != nil {
		return "", err
	}
	plain, err := ccmOpen(key, nonce, []byte("ARRIS"), blob, 16)
	if err != nil {
		return "", fmt.Errorf("captcha: %w", err)
	}

	code := strings.TrimSpace(string(plain))
	if code == "" {
		return "", fmt.Errorf("captcha: decoded an empty code")
	}
	return code, nil
}

// CaptchaImage arms and downloads the captcha picture, for the case where the
// audio code cannot be read and a person has to look at it.
func (c *Client) CaptchaImage(n Network) ([]byte, error) {
	if _, err := c.Get(fmt.Sprintf("/wireless_network_configuration_edit.php?id=%d", n.ID)); err != nil {
		return nil, err
	}
	res, err := c.Get(fmt.Sprintf("/purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3&%d", time.Now().UnixNano()))
	if err != nil {
		return nil, err
	}
	if res.Status != http.StatusOK || len(res.Body) == 0 {
		return nil, fmt.Errorf("captcha image unavailable (HTTP %d)", res.Status)
	}
	return res.Body, nil
}

func firstGroup(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}
