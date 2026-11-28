package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/Netquor/arris/internal/gateway"
)

// captchaRetries is how many codes are tried before the change is dropped.
const captchaRetries = 3

// applyWithCaptcha sends one network's settings, dealing with the captcha gate.
//
// The first attempt goes out without a code: that is how the requirement is
// discovered, and if a future firmware drops it nothing here has to change.
func (a *App) applyWithCaptcha(net gateway.Network, target gateway.WifiState) error {
	err := a.client.ApplyWifi(net, target, "")
	if err == nil {
		return nil
	}
	if !errors.Is(err, gateway.ErrCaptcha) {
		return err
	}

	for attempt := 1; attempt <= captchaRetries; attempt++ {
		code, err := a.captchaCode(net)
		if err != nil {
			return err
		}
		err = a.client.ApplyWifi(net, target, code)
		if err == nil {
			return nil
		}
		if !errors.Is(err, gateway.ErrCaptcha) {
			return err
		}
		fmt.Fprintf(a.stdout, "  %s\n", a.s.yellow(fmt.Sprintf("code %q was not accepted", code)))
	}
	return fmt.Errorf("%s: captcha not accepted after %d tries", net.Key, captchaRetries)
}

// captchaCode returns a code for the current session.
//
// The gateway publishes the same code it speaks aloud in its audio captcha, so
// normally no picture is involved. Only when that path is unavailable does the
// CLI fall back to showing the image and asking for what it says.
func (a *App) captchaCode(n gateway.Network) (string, error) {
	code, err := a.client.CaptchaCode(n)
	if err == nil {
		fmt.Fprintf(a.stdout, "  %s %s\n", a.s.dim("captcha"), a.s.bold(code))
		return code, nil
	}
	if !a.tty {
		return "", fmt.Errorf("%v (no terminal to type the code on)", err)
	}

	image, imgErr := a.client.CaptchaImage(n)
	if imgErr != nil {
		return "", errors.Join(err, imgErr)
	}
	path, writeErr := writeCaptcha(image)
	if writeErr != nil {
		return "", writeErr
	}

	fmt.Fprintln(a.stdout)
	fmt.Fprintf(a.stdout, "  %s\n", a.s.yellow("the gateway wants a captcha before it will change wi-fi"))
	fmt.Fprintf(a.stdout, "  %s\n\n", a.s.dim("image: "+path))
	openFile(path)

	return a.readLine(a.s.cyan("  captcha code: "))
}

// writeCaptcha stores the image so it can be opened and read.
func writeCaptcha(data []byte) (string, error) {
	f, err := os.CreateTemp("", "arris-captcha-*.bmp")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return "", err
	}
	return f.Name(), nil
}

// openFile makes a best effort to show the image, without caring whether the
// desktop cooperates.
func openFile(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	_ = cmd.Start()
}

// cmdCaptcha prints the code and saves the image, for checking the gate by hand.
func (a *App) cmdCaptcha(words []string) error {
	key := "primary-2g"
	if len(words) > 0 {
		key = words[0]
	}
	net, ok := gateway.NetworkByKey(key)
	if !ok {
		return fmt.Errorf("unknown network %q — try one of: %s", key, networkWords())
	}
	if err := a.require(); err != nil {
		return err
	}

	code, codeErr := a.client.CaptchaCode(net)
	if codeErr != nil {
		fmt.Fprintf(a.stdout, "  %s %v\n", a.s.yellow("audio code unavailable:"), codeErr)
	} else {
		fmt.Fprintf(a.stdout, "  %s %s\n", a.s.dim("captcha code"), a.s.bold(code))
	}

	if image, err := a.client.CaptchaImage(net); err == nil {
		if path, err := writeCaptcha(image); err == nil {
			absolute, _ := filepath.Abs(path)
			fmt.Fprintf(a.stdout, "  %s %s\n", a.s.dim("image       "), absolute)
		}
	}
	a.persist()
	return nil
}
