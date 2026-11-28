# Protocol notes

What the CLI relies on. Everything here was observed against a SURFboard G36
running `AR01.05.020.13_032624_735.NCS.20`.

The admin interface is server-rendered PHP plus JSON handlers. There is no SSH,
no telnet and no documented API.

## Session

```
GET  /login.php                                  -> 200, sets PHPSESSID
PUT  /actionHandler/ajaxSet_login.php            {"username":"admin","password":"…"}
PUT  /actionHandler/ajaxSet_SessionActive.php    {"session_takeover":true}
POST /actionHandler/ajaxSet_SessionActive.php    {}                    (heartbeat)
PUT  /actionHandler/ajaxSet_logout.php           {}
```

- A wrong password answers **409**; missing fields answer **400**. A successful
  login answers 200, but the reply cannot be trusted: verify with
  `GET /at_a_glance.php` (401 logged out, 200 logged in).
- `GET /actionHandler/ajax_userbar.php` answers 200 with WAN status even logged
  out — it feeds the pre-login landing page and is never an auth check.
- If another admin session is live, login answers
  `{"session_overtake":true}` and does nothing. The takeover `PUT` is what
  actually logs the other session out.
- The takeover reply carries `X-CSRF-Token`, and it rotates `PHPSESSID`. Both
  must be adopted.

### CSRF

Every mutating request needs `X-CSRF-Token`. A write without it answers **401
and destroys the session server-side** — every client, including the browser.
A GET without it is harmless. The client therefore refuses to send a write when
it has no token rather than risk the session.

### After a change

A Wi-Fi write restarts services a few seconds later. The web session dies with
them, but the gateway keeps counting it as active: logins answer
`session_overtake` indefinitely, and the takeover prompt appears in the browser
even though no browser holds anything.

Logging out after that is a no-op (the session is already gone). Taking the
stale session over and logging out again does clear it. The gateway's login
endpoint also blackholes requests for up to about a minute right after the
restart; those are retried.

## Pages the CLI reads

| page | use |
|---|---|
| `GET /login.php` | landing page: firmware image, firewall level, SSID list; unauthenticated |
| `GET /at_a_glance.php` | authentication check and product-registration state |
| `GET /wireless_network_configuration_edit.php?id=N` | one network's settings |
| `GET /restore_reboot_download.php` | encrypted configuration archive |

The landing page only exists for anonymous clients: once authenticated,
`/login.php` renders the dashboard, so `show summary` reads it on a clean cookie
jar and restores the session afterwards.

### Networks

`id` on the edit page: 1 primary 2.4 GHz, 2 primary 5 GHz, 3 secondary 2.4 GHz,
4 secondary 5 GHz, 7 guest 2.4 GHz, 8 guest 5 GHz. Ids 5 and 6 are dead routes
(`URL is invalid!`).

Field sources on the page:

- SSID: `value` of `#network_name`
- security: `selected` option of `#security` (`WPA3-Personal`,
  `WPA3-Personal-Transition`, `WPA2-Personal`, `WPA-WPA2-Personal`, `None`)
- broadcast: `checked` on `#broadcastSSID`
- WMM: `checked` on `#enableWMM`
- radio: the server-side ternary in
  `$("#wireless_network_switch").radioswitch({ …, state: true ? "on" : "off" })`
- passphrase: **never rendered**. A write omits `network_password` to keep the
  stored one.

## Wi-Fi write

```
PUT /actionHandler/ajaxSet_wireless_network_configuration_edit.php
```

```json
{
  "radio_enable": true,
  "ssid": 1,
  "network_name": "HomeNet",
  "security": "WPA3-Personal-Transition",
  "enable_wmm": true,
  "broadcast_ssid": false,
  "network_password": "…",     // only when changing it
  "__captcha": "ZL2N"
}
```

`200` means applied, `470` means captcha missing or wrong, `401` means the
session is gone. The reply body is empty; read the page back to confirm.

## Captcha

The write is gated. Two forms of the same code exist:

- image: `GET /purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3&<ms>`
  (204×45, 1-bit BMP)
- audio text: `GET /purecaptcha_txt.php?pwd=<ms>` — hex ciphertext of the code

The page binds both to the session and embeds the key material in
`speakCaptcha()`:

```js
key        = sjclPbkdf2(pwd, "<salt>", 1000, 128)
captchaStr = sjclCCMdecrypt(key, <hex>, "<nonce>", "ARRIS", 128)
```

`salt` (8 bytes) and `nonce` (8 bytes) come from that function on the edit page
and change per page load. Derivation is PBKDF2-HMAC-SHA256, 1000 iterations,
16-byte key; the ciphertext is AES-128-CCM with a 16-byte tag over the
associated data `ARRIS`, tag appended to the ciphertext.

Because the audio form is the page's own accessibility path, the CLI uses it and
prints the code it is about to send. The image remains the fallback.

## Restart and restore

```
PUT /actionHandler/ajaxSet_Reset_Restore.php   {"action":"restart","module":"…"}
PUT /actionHandler/ajaxSet_Reset_Restore.php   {"action":"restore","module":"…"}
```

- restart: `wifi`, `wifi-router`, `gateway`
- restore: `wifi`, `gateway`, `password` (the last one resets the admin password
  to the one printed on the label)

No captcha, no re-authentication. `restart wifi` bounces the radios,
`restart gateway` reboots, `restore gateway` reboots with defaults.

## Configuration archive

```
GET  /restore_reboot_download.php              -> ~20 KB, OpenSSL "Salted__"
POST /restore_reboot_upload.php                 multipart field: backup_config
```

The download is AES-CBC under `Salted__` with a passphrase that is not exposed
anywhere in the interface.

The upload is less informative than it looks: a request without a readable
`backup_config` part answers **409 `Error! Upload failed.`**, but *any* readable
file answers **200 with an empty body** — valid archive or not. A real archive
makes the gateway restart, which usually kills the connection before the reply
arrives. So a 200 means "received", never "checked".

## Dead routes

`wireless_network_configuration_edit.php?id=5|6`, `managed_sites_edit.php`,
`static_addresses_edit.php` and `logout.php` all render `URL is invalid!`.
There is no firmware-update endpoint in this firmware.
