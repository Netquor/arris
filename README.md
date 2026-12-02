# arris

A command line for the ARRIS SURFboard G36 cable gateway, in the shape of a
network CLI: verbs, a staged candidate configuration, `commit`, `save`, `exit`.

The G36 has no SSH or telnet. Everything below drives the same web admin
interface a browser uses, and behaves the way that interface behaves — including
the parts that are awkward.

## Install

```sh
go build -o arris .
```

One binary, no runtime dependencies. Go 1.24 or newer.

## Quick start

```sh
export ARRIS_PASSWORD='the admin password'      # optional; otherwise prompted
arris show summary                              # works logged out
arris login
arris show wifi
arris set wifi primary-2g ssid HomeNet
arris set wifi primary-5g passphrase correct-horse-battery
arris compare
arris commit                                    # type "commit"
arris exit
```

`arris configure` gives the same verbs in a loop, with the staged state shown in
the prompt.

## Commands

| | |
|---|---|
| `show summary` | device, firmware, firewall level, setup-wizard state, network names |
| `show wifi` | per-network SSID, security mode and radio state |
| `show session` | session state and anything staged |
| `show config` | the configuration saved on this machine |
| `show registration` | whether the product-registration banner is armed |
| `heartbeat` | is the session still ours? |
| `login [force]` | log in; `force` takes over a session held elsewhere |
| `logout` | end the session, keep staged work |
| `exit` | end the session and leave (staged work warns) |
| `set wifi <network> <field> <value>` | stage a change |
| `delete wifi <network> <field>` | unstage a field |
| `compare` | staged changes against the running gateway |
| `commit` | apply the candidate (type `commit`) |
| `save` | write the running configuration to this machine |
| `discard` | drop the candidate |
| `backup <path>` | download the encrypted configuration archive |
| `restore <path>` | send an archive back (type `restore`) |
| `restart <wifi\|router\|gateway>` | restart part or all of the gateway |
| `reset <wifi\|gateway\|password>` | factory defaults, or the label password |
| `captcha [network]` | print the captcha code and save the image |

Networks: `primary-2g`, `primary-5g`, `secondary-2g`, `secondary-5g`,
`guest-2g`, `guest-5g`.

Fields: `ssid`, `security`, `passphrase`, `broadcast`, `wmm`, `enabled`.

Security words: `wpa3`, `transition` (WPA2/WPA3 mixed, the default), `wpa2`,
`legacy`, `open`.

## How it behaves

**Staged changes.** `set` writes a candidate on this machine; the gateway is not
touched until `commit`. `compare` shows each field next to its live value, so a
candidate that matches the device is visible before anything is sent.

**Commit asks for the word.** Destructive and semi-destructive actions never take
`y`. `commit`, `restart`, `reset <target>`, `restore` and `exit` with staged work
each require the command's own word typed out.

**Commit verifies.** After each write the network is read back and checked field
by field; a write the firmware quietly ignored is reported as such. The candidate
is only cleared once everything applied.

**One admin session.** The gateway allows exactly one. A plain login reports
`another admin session is active` and exits 2 rather than kicking a browser out.
`login force` takes the session over, and says so.

**Changes restart gateway services.** Applying Wi-Fi settings drops the admin
session a few seconds later. `commit` closes the session for you on the way out;
the next command logs in again, which can take up to a minute while the gateway
settles (the CLI prints why it is waiting).

**Captcha.** The firmware gates Wi-Fi writes behind a captcha. The CLI reads the
code from the gateway's own audio-captcha endpoint, shows it, and sends it. If
that endpoint ever fails, it opens the captcha image and asks for the code
instead. See `docs/protocol.md`.

**Side-effect-free reads.** `show summary` and `backup` use the interface's
normal endpoints; `show wifi` and `commit` hold the session while they work.

## State on this machine

Everything lives under `os.UserConfigDir()/arris` — on macOS
`~/Library/Application Support/arris`:

| file | contents |
|---|---|
| `session.json` | cookies and CSRF token, mode 0600. Deleted when the session ends |
| `candidate.json` | staged changes; absent when nothing is staged |
| `config.json` | the last `save` |

The admin password is never written anywhere. `ARRIS_PASSWORD` is read from the
environment, otherwise prompted with echo off.

## Environment

| | |
|---|---|
| `ARRIS_DEVICE` | gateway address, default `http://192.168.0.1` |
| `ARRIS_PASSWORD` | admin password |
| `NO_COLOR` | plain output |

Flags are limited to `--device` and `--verbose`; everything else is a word.

Exit codes: `0` done, `1` error or cancelled, `2` another admin session is active.

## Limits

- No firmware update: this firmware exposes no update endpoint in the web UI.
- Configuration archives are encrypted (`OpenSSL Salted__`), and the passphrase
  is not exposed anywhere in the interface, so `backup` produces a file the CLI
  cannot read.
- `restore` delivers the archive but cannot verify it: the gateway answers 200
  for any file it can read, and only a valid archive actually restarts it.
- Only Wi-Fi settings are staged. WAN, firewall, DHCP and port forwarding are
  not modelled.

Protocol notes: [docs/protocol.md](docs/protocol.md). How the interface was
mapped, and the offline mock it was worked out on: [research/](research/).
