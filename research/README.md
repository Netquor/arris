# research

The working notes this CLI was built from: the G36's admin interface mapped page
by page, and the offline mock used to take a related SURFboard image apart
without sending anything to a real gateway.

## `g36/`

Measured against a retail G36 on firmware `AR01.05.020.13_032624_735.NCS.20`,
2026-11-28.

| file | |
|---|---|
| `surfboard-admin-ui-map.md` | every page and endpoint the crawl found: title, forms, fields, the `actionHandler` each button calls, and the auth gate each URL actually has |
| `surfboard-admin-ui-map.json` | the same inventory, machine-readable |
| `crawl.mjs` | the crawler that produced both. Walks the authenticated pages, then repeats the walk with no session to record the real gate |
| `wizard.mjs` | zero-dependency Node driver for the setup wizard, session operations, Wi-Fi, the registration banner and the captcha — the prototype the Go CLI replaced |
| `router-defaults.md` | captured defaults plus the behaviour that took experiments to find: CSRF, the session ghost after a Wi-Fi write, the captcha derivation, restore upload semantics |

Both scripts take the admin password from `--password`, `$MODEM_PW`, or
`~/.modempw`:

```sh
node crawl.mjs --out .
node wizard.mjs audit --force
node wizard.mjs wifi
```

The crawl needs an idle gateway: it logs in, so it will boot a session your
browser is holding, and a browser login will boot the crawl.

## `mock/`

The admin web app of a CODA6X 8.5.0.0.4b1 image — a different, Hitron-built
SURFboard — served from the laptop over a stand-in RDKB data model. It is not
the G36's app, but it is the same PHP/Fat-Free shape reading `getStr()` and
`setStr()`, which is why the auth, CSRF, captcha and exec behaviour was worked
out here before anything was sent to a gateway.

The scripts expect the extracted image at `research/work/rootfs`, with the web
app in `work/rootfs/www/hitron`. That is vendor code and is not redistributed
here.

| file | |
|---|---|
| `mktree.sh` | copies the shipped app to `mock/tree` and applies one PHP 8 compatibility patch |
| `seed.py` | writes `state.json`: 542 keys, 2 radios, 8 SSIDs, 8 hosts, the factory account layout |
| `run.sh` | `php -S 127.0.0.1:8080` with `router.php` and `prepend.php` |
| `smoke.sh` | logs in and GETs every interesting route, printing status and byte count |
| `bin/` | `syscfg` and `uci` shims for the helpers the app shells out to |

```sh
unzip CODA6X-*.zip -d work
./mock/run.sh &
./mock/smoke.sh
```

## Sanitised

Nothing here identifies the gateway these notes were captured from. The SSIDs,
the factory Wi-Fi key, the serial and the MAC are replaced with stand-ins
(`G36-A1B2`, `012345678901`, `0000000000000000`, `00:11:22:33:44:55`). The
mock's vendor account hash is replaced with a crypt of `mockpassword`, and its
smoke test logs in with that.

## Not in this tree

Left out because they are large, third-party, or not ours to publish:

- the vendor firmware package (115 MB) and its extracted rootfs, kernels and
  DTB (~635 MB) — downloadable from the vendor
- the disassembly and per-binary analysis of that image (~563 MB)
- the wider network survey the mock's branding was modelled on: host lists and
  port scans of addresses that are not ours
- `mock/rdkb.log`, a 476 KB captured console log

The G36's own protocol summary lives in [../docs/protocol.md](../docs/protocol.md).
