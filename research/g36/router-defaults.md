# SURFboard (Xfinity) — captured 2026-11-28

> SSIDs, the factory Wi-Fi key, the serial and the MAC are stand-ins; see
> [../README.md](../README.md#sanitised).

Gateway: http://192.168.0.1 — ARRIS SURFboard (PHP UI)
Admin user: `admin`
Admin password: set during the setup wizard; not readable from the UI
Software image: `AR01.05.020.13_032624_735.NCS.20`
Firewall security level: Medium

## Wi-Fi networks (from device Wi-Fi Status)

| Group | Band | SSID |
|------|------|------|
| Primary Home | 2.4 GHz | `G36-A1B2` |
| Primary Home | 5 GHz | `G36-A1B2-5G` |
| Secondary Home | 2.4 GHz | `G36-A1B2-2` |
| Secondary Home | 5 GHz | `G36-A1B2-5G-2` |
| Guest | 2.4 GHz | `G36Guest-A1B2` |
| Guest | 5 GHz | `G36Guest-A1B2-5G` |

- Primary Security: **WPA2/WPA3 Mixed Personal (AES)** (internal `WPA3-Personal-Transition`)
- Primary password (factory default): `012345678901` (printed on gateway label; the Wi-Fi edit page's
  JS hardcodes `network_password != "012345678901"` as its "still default" check).
- Note: the Wi-Fi password is **not extractable from the UI** — the field uses
  `passwordElement({editable:false})` ("power users should not be able to see it, only change it").

## Time defaults

- Time zone: automatic
- Time format: 24 hour
- Date format: MM/DD/YYYY

## Info / extraction endpoints

### Unauthenticated landing
`GET /` → 302 `/custom/1/landing.php` → 302 → **`/login.php`** (this is the pre-login dashboard).
Server-rendered; SSIDs are plain in the HTML:
- SSID: `<span class="value ssidValue">G36-A1B2</span>` (inside `#wifi-status`, grouped by
  Primary Home / Secondary Home / Guest)
- Device info: `<span class="readonlyLabel">Software Image Name:</span><span class="value">…</span>`
- Also shows Ethernet/Wi-Fi on-off and `Firewall Security Level:`.
- Regex: `class="value ssidValue">([^<]+)<` and `Software Image Name:</span>\s*<span class="value">([^<]+)<`

### Status JSON — UNAUTHENTICATED (info leak)
`GET /actionHandler/ajax_userbar.php` →
`{"battery":…,"internet":{"connected":true,"ip":"<WAN IP>"},"ethernet":{"enabled":…,"connected_devices":N},
"wifi":{"enabled":…,"connected_devices":N},"moca":…,"firewall":{"level":"Medium"}}`

- **This endpoint is not gated.** It returns 200 with real data (WAN IP, device counts,
  firewall level) with no session at all — it feeds the pre-login landing page.
- Consequence: it is **useless as an auth check** — it always looks authenticated.
  Use `at_a_glance.php` instead: **401 logged out, 200 logged in**.

### Authenticated dashboard / Wi-Fi per-network
- Dashboard: `GET /at_a_glance.php` (after `/` + login)
- Per network: `GET /wireless_network_configuration_edit.php?id=1|2|3|4|7|8`
  (id 1/2/3/4 = primary/secondary 2.4/5, 7/8 = guest 2.4/5)
  → SSID in `<input id="network_name" value="…">`; security in `#security` select;
  broadcast `#broadcastSSID`, WMM `#enableWMM`, radio state in the server-side ternary of
  `$("#wireless_network_switch").radioswitch({ …, state: true ? "on" : "off" })`.
  The passphrase is never rendered.

### Wi-Fi write (captcha-gated)

`PUT /actionHandler/ajaxSet_wireless_network_configuration_edit.php`

```json
{"radio_enable":true,"ssid":1,"network_name":"…","security":"WPA3-Personal-Transition",
 "enable_wmm":true,"broadcast_ssid":true,"network_password":"…","__captcha":"ZL2N"}
```

- Omit `network_password` to keep the stored one — the only way to rename an SSID without
  resetting its passphrase.
- Answers: `200` applied (empty body), `470` captcha missing/wrong, `401` session gone.
- Read the network back to confirm; the reply body says nothing.
- Captcha image: `GET /purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3&<ms>`
  (204×45, 1-bit BMP).
- **The same code is available as text**: `GET /purecaptcha_txt.php?pwd=<ms>` returns hex
  ciphertext, and the page's `speakCaptcha()` decrypts it locally:
  `key = sjclPbkdf2(pwd, salt, 1000, 128)`, `sjclCCMdecrypt(key, hex, nonce, "ARRIS", 128)`.
  `salt` and `nonce` are 8 bytes each, embedded in that function, and change per page load.
  Equivalent: PBKDF2-HMAC-SHA256 (1000 iterations, 16-byte key), AES-128-CCM, 16-byte tag,
  AAD `ARRIS`. Verified live; this is what the Go CLI uses, and it prints the code it sends.

## Product Registration banner (at_a_glance.php)

`at_a_glance.php` calls `showRegistrationDialog()` on load — a `$.virtualDialog` (not a real banner) with
three buttons and this endpoint:

`PUT /actionHandler/ajaxSet_product_registration.php` body `{"status": <status>}`

| Button | status sent | Effect |
|--------|-------------|--------|
| Register | `registered` | then redirects to arris.force.com registration URL |
| Ask me later | *(none)* | hides only for this page view — **reappears on reload** |
| Stop asking | `registration_declined` | **permanent** — server stops injecting the dialog |

- To permanently disable: `PUT /actionHandler/ajaxSet_product_registration.php {"status":"registration_declined"}`
  (authenticated; send `X-CSRF-Token`). Returns `[]` with HTTP 200.
- **Verified 2026-11-28**: applied `registration_declined`; later `GET at_a_glance.php` renders the
  `showRegistrationDialog` *function definition* but **no invocation** (call-site count 1 → 0), so the
  modal never appears. The dead function stays in the markup — grep for `showRegistrationDialog();`
  (with semicolon), not for the function name, or you'll get a false positive.
- There is **no read endpoint** for the status (`ajaxGet_product_registration.php` etc. → 302 to login).
  The only signal is presence/absence of the call site in `at_a_glance.php`.
- The "Register" redirect leaks the device identity:
  `sno=0000000000000000` (serial), `madd=00:11:22:33:44:55` (MAC), `mno=G36` (model).

## Auth + wizard endpoints (plain JSON — encryption hard-disabled)

- Login: `PUT /actionHandler/ajaxSet_login.php` body `{username, password}`
  → if response `{"session_overtake":true}`, then
  `PUT /actionHandler/ajaxSet_SessionActive.php` body `{"session_takeover":true}`
- Logout: `PUT /actionHandler/ajaxSet_logout.php`
- Step 1 (pre-config only): `PUT /actionHandler/ajaxSet_wizard_step1.php`
  body `{new_password, old_password:"", __captcha}`
- Captcha decode: `GET /purecaptcha_txt.php?pwd=<ms>` then AES-128-CCM
  (PBKDF2-HMAC-SHA256, salt hex `285c6d31bdd1a65b`, 1000 iters, 16B key;
  nonce hex `1036afd1df30fecd`; AAD `ARRIS`; 16B tag). Image: `/purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3`
  - `pwd` **must** be a ms timestamp: any other value answers
    `URL is invalid! It should not be modified manually.`
  - The decode is **pre-config only** (proven there: decrypted a live captcha to `3T4P`).
    Once configured, the same endpoint still answers and still keys off `pwd`, but the blob
    no longer authenticates — 3960 combinations of salt / iterations / key size / nonce / AAD /
    layout were tried, none matched. Treat the decode as a setup-wizard capability.
- Step 2: `PUT /actionHandler/ajaxSet_wizard_step2.php`
  body `{network_setting_24g:{security,network_name,network_password}, network_setting_5g:{...}}`
  (`network_password` omitted when `security` is `None`; the UI's fields are
  `network_name`/`security`/`network_password` and `network_name1`/`security1`/`network_password1`)
- Step 3: `PUT /actionHandler/ajaxSet_wizard_step3.php`
  body `{time_zone, time_format, date_format}` (then logs out)
  - `time_zone`: `""` = automatic, else an IANA name from the page list (e.g. `US/Pacific`)
  - `time_format`: `"12"` or `"24"`; `date_format`: `MM/DD/YYYY` | `DD/MM/YYYY` | `YYYY/MM/DD`
- Reboot: `PUT /actionHandler/ajaxSet_Reset_Restore.php` body `{action:"restart", module:"gateway"}`

## Session lifecycle (single-admin-session device)

| Call | Effect |
|------|--------|
| `PUT ajaxSet_login.php {username,password}` | `200` + `{"session_overtake":true}` when another admin session is live |
| `PUT ajaxSet_SessionActive.php {"session_takeover":true}` | boots the other session; **the response carries the `X-CSRF-Token`** |
| `POST ajaxSet_SessionActive.php` (no body) | heartbeat: `200` = still ours, `401` = taken over/expired |
| `PUT ajaxSet_logout.php` | ends the session |

Login failure codes (there is **no JSON error body** for these):
- `409` — `Invalid Login Credentials!` (wrong password)
- `400` — `{"password":"parameter value failed validation."}` (empty/malformed)

Gotchas found while building the driver:
- **No CSRF token is issued on a login that needs takeover** — it only arrives in the
  `X-CSRF-Token` header of the takeover response. Without it, every later write 401s.
- The **heartbeat requires `X-CSRF-Token`** (401 without it). Body is irrelevant
  (none / `{}` / `null` all work). So a 401 heartbeat is only meaningful once a token exists.
- **Takeover intermittently 401s** when logins fire in rapid succession (the previous session
  is still winding down). Verify with an authenticated request and retry with backoff —
  it succeeded on every attempt in isolation, so don't treat one 401 as fatal.
- **Right after a session ends the login endpoint can blackhole the request** instead of
  answering: it hangs until the client gives up (~30 s observed), then works normally. That
  surfaces as a timeout abort, not a 4xx, so `login()` retries a timeout with a 5 s backoff
  rather than failing. Do not read it as "wrong password" or a dead gateway — plain
  `GET /login.php` kept answering in ~1 s the whole time.
- A successful login and a takeover-needed login both answer `200`, so always verify with an
  authenticated call (`at_a_glance.php`). A wrong password is `409`; an empty one is `400`.
- `ajax_userbar.php` always answers 200 (see above) — never use it as the auth check.
- **CSRF is mandatory on every write.** The UI keeps the token in
  `sessionStorage.CsrfToken` and installs a global `$.ajaxSetup({beforeSend})` that
  stamps `X-CSRF-Token` on *every* ajax call — which is why the page JS itself never
  mentions it. A write without the header gets `401` **and invalidates the session
  server-side** (the captured `PHPSESSID` is dead afterwards), so one sloppy write logs
  every client out. A GET without the header is harmless (`200`). `wizard.mjs` refuses a
  token-less write locally (`csrf_missing`) instead of spending the session.
- **Takeover detection** therefore needs no ambiguity: after a verified login, a `401`
  from `heartbeat` can only mean someone else holds the session. Reusing a saved jar
  (`--jar`) is what makes that a real signal — logging in first would silently take the
  session back and hide the takeover.
- Once authenticated, `GET /login.php` renders the *dashboard*, not the pre-login landing page.
  Scrape the landing SSIDs/device info from a **clean session**, or you get empty results.
- **A Wi-Fi write kills the session a few seconds later, and leaves a ghost.** The write
  restarts services; the session dies with them, but the device keeps counting it as active.
  From then on `ajaxSet_login` answers `{"session_overtake":true}` to everyone — including
  the browser — even though nothing holds the session. A logout sent after that point is a
  no-op (`200`, nothing cleared). Taking the ghost over and logging out again *does* clear
  it. The login endpoint also accepts connections and then never answers for ~30–60 s after
  the restart, so a client needs retries there.

## Tooling: `wizard.mjs`

Zero-dependency driver in this repo (`node wizard.mjs <command>`):

```
info                     device info + all SSIDs (no auth)
login [--force]          log in; --force takes over an active session
heartbeat                is our session still alive? (needs --jar)
audit [--force]          info + session + wifi + banner + wizard state
wifi                     per-network SSID + security
banner                   is the Product Registration modal still armed?
decline-registration     permanently disable it
captcha                  decrypt the captcha (pre-config only)
step1 --new-password P   set the admin password (initial setup only)
step2 [--24ssid S --24pass P --24sec S --5ssid S --5pass P --5sec S]
step3 [--tz ZONE --time 24 --date MM/DD/YYYY]
reboot                   restart the gateway
```

Global: `--json`, `--verbose`, `--password P`, `--base URL`, `--jar FILE`.
`--jar` persists cookies + CSRF so a later run reuses the session — that is what makes
`heartbeat` a genuine boot-detector (otherwise it would have to log in, which masks the takeover).
Any command that logs in for its own work (`wifi`, `banner`, `audit`, `decline-registration`,
wizard steps) **logs out again before exiting**, so the gateway is never left holding a
session your browser then can't enter. `login`, `heartbeat` and `logout` are exempt, and a
reused `--jar` session is left alone. Exit codes: `0` ok, `1` error, `2` another session is
active (no `--force`).

## Admin UI map

Full inventory in **`surfboard-admin-ui-map.md`** (readable) and
**`surfboard-admin-ui-map.json`** (machine-readable). Regenerate with `node crawl.mjs`
(`--render-only` rebuilds the markdown from the JSON without re-crawling).

- **57** authenticated pages, **65** distinct endpoints across GET / PUT / POST / DELETE.
- Endpoint discovery is derived from the pages' own JS, so each endpoint is recorded with
  the function that triggers it (e.g. `ajaxSet_wizard_step2.php` ← `click_save()`).
- `ajaxSet_*` names are also used for **reads** (`readServerRecord`) — trust the method, not the name.
- Every page is 401 without a session, with two exceptions: `opensource.php` (static licence
  text) and `docsis_rf_spectrum_analyzer.php` (page shell renders, but its data handler is 401).
- Each page also carries the shared chrome: `ajax_language.php`, `ajax_userbar.php`,
  `ajaxSet_logout.php`, `ajaxSet_SessionActive.php`.
- Every write needs `X-CSRF-Token` (the chrome injects it via `$.ajaxSetup` from
  `sessionStorage.CsrfToken`); a token-less write 401s *and* kills the session, a
  token-less GET is fine. See "Session lifecycle" above.
- No `restore`/upload command is wired into the CLI; the upload endpoint is mapped and
  callable via `Gateway.upload()` but deliberately never exercised with a real config.

### Config backup (Restart/Restore)

`GET /restore_reboot_download.php` (auth-gated) returns
`backup_<YYYYMMDDHHMMSS>.cfg` (~20 KB) containing the whole gateway config.

- Envelope is OpenSSL `enc`: `Salted__` + 8-byte salt + AES-CBC ciphertext (block-aligned).
- Passphrase is not exposed anywhere in the web UI. A bounded trial of obvious candidates
  (serial, MAC, model, SSID, admin password, vendor names × aes-128/192/256-CBC ×
  md5/sha256 KDF) did not decrypt it.
- Decrypting it would yield the stored admin credential, Wi-Fi PSKs and all
  service/mapping rows — the right path is the firmware image, not guessing.

### Restore / upload

`POST /restore_reboot_upload.php`, multipart, single field **`backup_config`** — that is
what the Restart/Restore page's `#upload-config` button sends through
`uploadFileToServer()` (which is why it is a plain `POST`, not an `ajaxSet_*` path).

- Anonymous `POST` → `401` (and, without `X-CSRF-Token`, the session dies). Missing or
  empty `backup_config` part → `409 "Error! Upload failed."`.
- **Any readable file is accepted**: a 17-byte text file gets `200` with an empty body,
  exactly like a real archive. The status therefore means "received", never "validated".
- Exercised once with the current 20,336-byte archive: the request timed out as the
  gateway restarted, the admin UI stopped answering for ~5 minutes, and the configuration
  came back unchanged. A garbage upload did not change the running config either, but
  nothing confirms whether it is held for the next boot.
- **No firmware-update endpoint exists in this UI** — no page or handler references a
  firmware image upload; the G36 takes firmware from the operator, not the web UI.

### Restart / restore surface (`ajaxSet_Reset_Restore.php`)

One endpoint carries every destructive button on Restart/Restore — a single authenticated
`PUT` with the CSRF token, **no captcha, no re-auth**:

| Body | Button | Effect |
|------|--------|--------|
| `{action:"restart", module:"wifi"}` | Restart Wi-Fi Module | restarts the radios only |
| `{action:"restart", module:"wifi-router"}` | Restart Wi-Fi & Router | restarts radios + router services |
| `{action:"restart", module:"gateway"}` | — (what `wizard.mjs reboot` sends) | full gateway reboot, ~2 min |
| `{action:"restore", module:"wifi"}` | Restore Wi-Fi Defaults | wipes Wi-Fi settings |
| `{action:"restore", module:"gateway"}` | Restore Gateway Defaults | wipes **all** settings, then reboots |
| `{action:"restore", module:"password"}` | Reset Admin Password | puts the admin password **back to the factory default on the label** |

The last row is the one that matters for this deployment: anyone holding an admin session can
revert the password to the printed default with one call. The admin password is therefore only
as private as the session — the UI's sole guard is a `jConfirm()` dialog. It was deliberately
**not** exercised (it would undo the password change).

### Admin password change (`account_management.php`)

`PUT actionHandler/ajaxSet_account_management.php` with
`{old_password, new_password, __captcha}`. The captcha is the blocker:

- The page renders `purecaptcha_img.php` (a real `image/bmp`, still served after setup)
  and the typewriter value must go into `__captcha`.
- `speakCaptcha()` on this page decrypts `purecaptcha_txt.php` with a *different*
  salt/nonce pair (`0f03d8909da5e230` / `77222306ff7965c2`) than the login page
  (`285c6d31bdd1a65b` / `1036afd1df30fecd`) — but both are dead once the gateway is
  configured (the blob still comes back, 40 hex chars, 4-byte CCM payload).
- So the password change is the one flow that genuinely needs the captcha image read,
  i.e. OCR. It was done by hand during setup and is not scripted.
