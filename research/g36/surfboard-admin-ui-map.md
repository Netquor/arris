# SURFboard G36 — Admin UI map

Crawled 2026-11-28T01:42:17.382Z against `http://192.168.0.1` (firmware `AR01.05.020.13_032624_735.NCS.20`).
SSIDs and keys are stand-ins; see [../README.md](../README.md#sanitised).

- **57** authenticated pages, **65** distinct endpoints
- **5** probed URLs answered with an error page (bad params / nonexistent)
- Session alive throughout the crawl: yes

Request-parameter encryption is hard-disabled in this firmware (`if (false)` in
`encryptParametersIfNeeded`), so every endpoint takes plain JSON.

## Navigation tree

The `#menu-*` markup on every page defines ten sections:

- **Gateway**
  - Summary
- **Connection**
  - Status
  - WAN
  - WAN Configuration
  - Local IP Network › IPv4
  - Local IP Network › IPv6
- **Wi-Fi**
  - Networks
  - 2.4 GHz Radio
  - 5 GHz Radio
  - MAC Filtering
  - WPS
- **Firewall**
  - IPv4
  - IPv6
- **Software**
  - System Hardware
  - Ethernet
  - Wireless
  - Front Panel
  - Time
  - Wizard
- **Connected Devices**
  - Devices
  - Static Addresses
- **Parental Control**
  - Managed Sites
  - Managed Services
  - Managed Devices
  - Reports
- **Advanced**
  - Port Forwarding
  - Port Triggering
  - DMZ
  - ALG
  - Routing
  - Dynamic DNS
  - Device Discovery
  - MAC Bridging
  - Services
- **Troubleshooting**
  - Logs
  - Diagnostic Tools
  - Wi-Fi Spectrum Analyzer
  - DOCSIS Spectrum Analyzer
  - Restart/Restore
- **User Account**
  - Account Management

Not in the nav, but reachable: `wan_configuration.php`, the eight
`wireless_network_configuration_edit.php` pages, the `*_edit.php` / `*_add.php`
sub-pages, `wizard_step1..3.php`, `opensource.php` and `restore_reboot_download.php`.

## Auth gate

Anonymous request result for every page (second pass, no cookies):

| Unauth status | Pages |
|---------------|-------|
| 200 | 2 |
| 401 | 55 |

Every admin page is gated except 2:

- `docsis_rf_spectrum_analyzer.php` — the page **shell** renders without auth, but its data handler `GET actionHandler/ajax_docsis_spectrum_analyzer.php` returns **401**, so nothing is disclosed — a gating inconsistency, not a leak
- `opensource.php` — static open-source licence text (~437 KB), no settings or device data

The real unauthenticated data leak is `actionHandler/ajax_userbar.php` — 200 with live WAN
IP, client counts and firewall level, with no session. `at_a_glance.php` is a correct auth
probe (401/200).

## Endpoint inventory

### GET (11)

| Endpoint | Used by | Trigger |
|----------|---------|---------|
| `actionHandler/ajax_docsis_spectrum_analyzer.php` | `docsis_rf_spectrum_analyzer.php` | `getSpectrumDataGraph()` |
| `actionHandler/ajax_network_diagnostic_tools.php` | `network_diagnostic_tools.php` | `showConnectivityDialog()`, `requestTraceroute()` |
| `actionHandler/ajax_parental_reports.php` | `parental_reports.php` | — |
| `actionHandler/ajax_troubleshooting_logs.php` | `troubleshooting_logs.php` | — |
| `actionHandler/ajax_userbar.php` | `at_a_glance.php`, `connection_status.php`, `wan.php`, `wan_configuration.php` …+51 more | `updateUserbar()` |
| `actionHandler/ajaxSet_alg.php` | `alg.php` | — |
| `actionHandler/ajaxSet_connected_devices.php` | `connected_devices.php` | — |
| `actionHandler/ajaxSet_mta_Line_Diagnostics.php` | `at_a_glance.php`, `wan_configuration.php`, `lan.php`, `wifi.php` …+3 more | `performMtaReset()` |
| `actionHandler/ajaxSet_static_addresses.php` | `static_addresses.php` | — |
| `actionHandler/ajaxSet_wireless_network_configuration.php` | `wireless_mac_filtering.php` | — |
| `purecaptcha_txt.php?pwd=<ms>` | `wan_configuration.php`, `local_ipv4_configuration.php`, `local_ipv6_configuration.php`, `wireless_network_configuration_edit.php?id=1` …+9 more | `speakCaptcha()` |

### PUT (36)

| Endpoint | Used by | Trigger |
|----------|---------|---------|
| `actionHandler/ajax_at_a_glance.php` | `at_a_glance.php` | `updateLanMode()` |
| `actionHandler/ajax_ddns.php` | `dynamic_dns.php` | `enableHandler()` |
| `actionHandler/ajax_front_panel.php` | `front_panel.php` | — |
| `actionHandler/ajax_language.php` | `at_a_glance.php`, `connection_status.php`, `wan.php`, `wan_configuration.php` …+51 more | `setLanguage()` |
| `actionHandler/ajax_managed_devices.php` | `managed_devices.php` | `updateManagedDeviceTable()` |
| `actionHandler/ajax_managed_services.php` | `managed_services.php` | — |
| `actionHandler/ajax_managed_sites.php` | `managed_sites.php` | — |
| `actionHandler/ajax_network_diagnostic_tools.php` | `network_diagnostic_tools.php` | `cancelTrace()` |
| `actionHandler/ajax_port_forwarding.php` | `port_forwarding.php` | — |
| `actionHandler/ajax_port_triggering.php` | `port_triggering.php` | `setupDeleteConfirmDialogs()` |
| `actionHandler/ajax_time.php` | `time.php` | `saveTimeSettings()` |
| `actionHandler/ajaxSet_account_management.php` | `account_management.php` | `savePasswordSettings()` |
| `actionHandler/ajaxSet_advanced_services.php` | `advanced_services.php` | `openEnableFFSDialog()` |
| `actionHandler/ajaxSet_alg.php` | `alg.php` | — |
| `actionHandler/ajaxSet_connected_devices.php` | `connected_devices.php` | — |
| `actionHandler/ajaxSet_DMZ_configuration.php` | `dmz.php` | — |
| `actionHandler/ajaxSet_firewall_config_v6.php` | `firewall_settings_ipv6.php` | `saveFirewall()` |
| `actionHandler/ajaxSet_firewall_config.php` | `firewall_settings_ipv4.php` | `saveFirewall()` |
| `actionHandler/ajaxSet_hardware_lan.php` | `lan.php` | `saveInterfaceSettings()` |
| `actionHandler/ajaxSet_IPv4_configuration.php` | `local_ipv4_configuration.php` | — |
| `actionHandler/ajaxSet_IPv6_configuration.php` | `local_ipv6_configuration.php` | `validate_v6addr_pool()` |
| `actionHandler/ajaxSet_logout.php` | `at_a_glance.php`, `connection_status.php`, `wan.php`, `wan_configuration.php` …+51 more | `sendActiveNotification()`, `$()`, `updateUserbar()`, `logout()` |
| `actionHandler/ajaxSet_mac_bridging.php` | `mac_bridging.php` | — |
| `actionHandler/ajaxSet_product_registration.php` | `at_a_glance.php`, `software.php` | `updateRegistrationStatus()` |
| `actionHandler/ajaxSet_Reset_Restore.php` | `at_a_glance.php`, `wan_configuration.php`, `lan.php`, `wifi.php` …+3 more | `reboot()`, `setResetInfo()` |
| `actionHandler/ajaxSet_RIP_configuration.php` | `routing.php` | — |
| `actionHandler/ajaxSet_static_addresses.php` | `static_addresses.php` | `openEditDialog()` |
| `actionHandler/ajaxSet_trust_computer.php` | `managed_sites.php`, `managed_services.php` | — |
| `actionHandler/ajaxSet_UPnP_configuration.php` | `device_discovery.php` | `init()` |
| `actionHandler/ajaxSet_wan_ip_configuration.php` | `wan_configuration.php` | `saveChanges()` |
| `actionHandler/ajaxSet_wireless_network_configuration_edit.php` | `wireless_network_configuration_edit.php?id=1`, `wireless_network_configuration_edit.php?id=2`, `wireless_network_configuration_edit.php?id=3`, `wireless_network_configuration_edit.php?id=4` …+2 more | `click_save()` |
| `actionHandler/ajaxSet_wireless_network_configuration.php` | `wireless_network_configuration.php`, `wireless_radio_configuration.php?id=1`, `wireless_radio_configuration.php?id=2`, `wireless_mac_filtering.php` …+1 more | `getNetworkConfig()`, `saveConfig()`, `saveFilter()`, `switchHostNameElement()` |
| `actionHandler/ajaxSet_wizard_step1.php` | `wizard_step1.php` | `next_step()` |
| `actionHandler/ajaxSet_wizard_step2.php` | `wizard_step2.php` | `click_save()` |
| `actionHandler/ajaxSet_wizard_step3.php` | `wizard_step3.php` | `clickSave()` |
| `actionHandler/ajaxSet_wps_config.php` | `wireless_network_configuration_wps.php` | — |

### POST (9)

| Endpoint | Used by | Trigger |
|----------|---------|---------|
| `actionHandler/ajax_managed_devices.php` | `managed_devices_edit.php` | `saveChanges()` |
| `actionHandler/ajax_managed_services.php` | `managed_services_edit.php` | `updateBlockTimeVisibility()` |
| `actionHandler/ajax_managed_sites.php` | `managed_sites_edit.php?block_method=url`, `managed_sites_edit.php?block_method=keyword` | `updateBlockTimeVisibility()` |
| `actionHandler/ajax_port_forwarding.php` | `port_forwarding_add.php` | — |
| `actionHandler/ajax_port_triggering.php` | `port_triggering_add.php` | — |
| `actionHandler/ajax_wifi_spectrum_analyser.php` | `wifi_spectrum_analyzer.php` | `startScanning()` |
| `actionHandler/ajaxSet_mac_bridging.php` | `mac_bridging.php` | `addMacBridgingDevice()` |
| `actionHandler/ajaxSet_static_addresses.php` | `connected_devices.php`, `static_addresses.php` | `openEditDialog()` |
| `actionHandler/ajaxSet_wps_config.php` | `wireless_network_configuration_wps.php` | `showWpsInProgress()` |

### DELETE (9)

| Endpoint | Used by | Trigger |
|----------|---------|---------|
| `actionHandler/ajax_ddns.php` | `dynamic_dns.php` | `setupDeleteConfirmDialogs()` |
| `actionHandler/ajax_managed_devices.php` | `managed_devices.php` | `removeManagedDevice()` |
| `actionHandler/ajax_managed_services.php` | `managed_services.php` | — |
| `actionHandler/ajax_managed_sites.php` | `managed_sites.php` | — |
| `actionHandler/ajax_port_forwarding.php` | `port_forwarding.php` | `removePortMapping()` |
| `actionHandler/ajax_port_triggering.php` | `port_triggering.php` | `setupDeleteConfirmDialogs()` |
| `actionHandler/ajaxSet_mac_bridging.php` | `mac_bridging.php` | `deleteNatDevices()` |
| `actionHandler/ajaxSet_static_addresses.php` | `connected_devices.php`, `static_addresses.php` | — |
| `actionHandler/ajaxSet_wps_config.php` | `wireless_network_configuration_wps.php` | `showWpsInProgress()` |

Naming is inconsistent in this firmware: `ajaxSet_*` handlers are also used for **reads**
(`readServerRecord`), so the method column, not the name, is authoritative.

Four endpoints appear on **every** page as part of the shared chrome and are omitted from
the per-page detail below: `PUT ajax_language.php` (language switcher),
`GET ajax_userbar.php` + `PUT ajaxSet_logout.php` + `POST ajaxSet_SessionActive.php`
(status bar, logout, session heartbeat).

**Every write must carry `X-CSRF-Token`.** No page JS sets it: the shared chrome installs
`$.ajaxSetup({beforeSend: … sessionStorage.getItem("CsrfToken")})`, so it is stamped on all
ajax traffic including GETs. Omitting it on a write returns `401` *and* destroys the
session server-side; omitting it on a GET is harmless.

## Notable endpoints

- `restore_reboot_download.php` — Downloads the full gateway config as `backup_<YYYYMMDDHHMMSS>.cfg` (OpenSSL `Salted__` envelope: 8-byte salt + AES-CBC ciphertext). Auth-gated. See "Config backup" below.
- `account_management.php` — Changes the admin password (`{old_password,new_password,__captcha}`). Its captcha is not machine-readable once the gateway is configured, so this flow needs OCR.
- `restore_reboot_upload.php` — `POST`, multipart field `backup_config`: restores a `.cfg` upload. 401 without a session/token, `409 "Error! Upload failed."` when the part is missing — but **any readable file answers `200` with an empty body**, valid archive or not. See "Restore upload" below.
- `restore_reboot.php` — `GET`, also the carrier of the whole Restart/Restore UI. Its Restart buttons answer with `reboot_gateway` / `reboot_wifi` flags, which the page turns into a logout+wait or a 90 s radio delay.
- `actionHandler/ajaxSet_product_registration.php` — Registration nudge. `{"status":"registration_declined"}` turns it off permanently.
- `actionHandler/ajaxSet_Reset_Restore.php` — Every destructive button on Restart/Restore: `restart` × `wifi|wifi-router|gateway`, `restore` × `wifi|gateway|password`. No captcha, no re-auth — `restore/password` puts the admin password back to the label default.
- `actionHandler/ajaxSet_mta_Line_Diagnostics.php` — VoIP MTA line reset — unrelated to networking but reachable from several pages.
- `actionHandler/ajax_userbar.php` — NOT auth-gated: returns WAN IP, client counts and firewall level with no session.

### Config backup

`GET /restore_reboot_download.php` → `text/plain;charset=utf-8`, `attachment; filename="backup_<timestamp>.cfg"`, 20336 bytes.

Format is the OpenSSL `enc` envelope: `Salted__` + 8-byte salt + AES-CBC ciphertext
(block-aligned), i.e. passphrase-encrypted with a key that is not exposed in the web UI.
Decrypting it would disclose the stored admin credential, Wi-Fi PSKs and every
service/mapping — worth pursuing against the firmware image. Obvious passphrase
candidates (serial, MAC, model, SSID, admin password, vendor names) were tried across
aes-128/192/256-CBC with md5 and sha256 key derivation: no match.

### Restore upload

`POST /restore_reboot_upload.php` — multipart, field `backup_config`. The Restart/Restore
page's `#upload-config` button builds a `FormData` and calls
`uploadFileToServer("restore_reboot_upload.php", …)`, which maps to
`communicateToServer("POST", url, false, …)` — `contentType:false` is what makes it a real
multipart request instead of JSON.

| request | answer |
|---------|--------|
| no session, or no `X-CSRF-Token` | `401` (and, without the token, the session dies) |
| `backup_config` part missing, empty, or wrongly named | `409 "Error! Upload failed."` |
| `backup_config` carries *any readable file* | `200`, empty body |

So a `200` means "received", never "validated": a 17-byte text file is accepted exactly like
a real archive. Exercised once with the current 20,336-byte archive: the request timed out as
the gateway restarted, the UI was unreachable for ~5 minutes, and the configuration came back
unchanged. A garbage upload left the running config untouched too, but nothing confirms
whether it is held for the next boot, so the CLI treats the upload as unverified.

### Wi-Fi write and captcha

Not part of the crawl above (the router's Wi-Fi pages are outside its scope), recorded here
because a client needs them:

- page: `GET /wireless_network_configuration_edit.php?id=N`, with `N` in 1,2,3,4,7,8
  (primary/secondary/guest × 2.4/5 GHz; 5 and 6 are dead routes)
- write: `PUT /actionHandler/ajaxSet_wireless_network_configuration_edit.php` with
  `{radio_enable, ssid:N, network_name, security, enable_wmm, broadcast_ssid, network_password?}`;
  omit `network_password` to keep the stored passphrase, which is never rendered
- answers: `200` applied (empty body), `470` captcha missing or wrong, `401` session gone
- captcha image: `GET /purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3&<ms>` (204×45,
  1-bit BMP)
- captcha code, audio form: `GET /purecaptcha_txt.php?pwd=<ms>` returns hex ciphertext;
  `speakCaptcha()` on the edit page derives `sjclPbkdf2(pwd, salt, 1000, 128)` and calls
  `sjclCCMdecrypt(key, hex, nonce, "ARRIS", 128)`. `salt` and `nonce` are embedded in that
  function and change per page load. In OpenSSL terms: PBKDF2-HMAC-SHA256, 1000 iterations,
  16-byte key, AES-128-CCM, 16-byte tag over the associated data `ARRIS`.

### Session lifecycle after a change

A Wi-Fi write restarts services a few seconds later. The admin session dies with them, but the
gateway keeps counting it as active: `PUT ajaxSet_login.php` answers
`{"session_overtake":true}` indefinitely, and the UI shows the takeover prompt to every
browser even though nothing holds the session. A logout sent after the restart is a no-op
(`200`, nothing cleared). Taking the stale session over and logging out again does clear it.
During the first ~30–60 s after the restart the login endpoint also accepts connections and
then never answers, so a client needs generous timeouts and retries there.

### Firmware update

There is no firmware-update page or handler in this UI. `software.php` only carries the
product-registration toggle; firmware is delivered by the operator.

## Page inventory

| Page | Title | Menu id | Gate | Fields | Endpoints |
|------|-------|---------|------|--------|-----------|
| `account_management.php` | User Account > Account Management | menu-user-account | 401 | 2 | 7 |
| `advanced_services.php` | Advanced > Services | menu-adv-service | 401 | 1 | 4 |
| `alg.php` | Advanced > ALG | menu-alg | 401 | 9 | 5 |
| `at_a_glance.php` | Summary | menu-at-a-glance | 401 | 1 | 7 |
| `connected_devices.php` | Connected Devices > Devices | menu-cdevices | 401 | 4 | 8 |
| `connection_status.php` | Connection > Status | menu-connection-status | 401 | 1 | 3 |
| `device_discovery.php` | Advanced > Device Discovery | menu-device-discovery | 401 | 3 | 4 |
| `dmz.php` | Advanced > DMZ | menu-dmz | 401 | 1 | 4 |
| `docsis_rf_spectrum_analyzer.php` | Troubleshooting > DOCSIS Spectrum Analyzer | menu-docsis-spectrum-analyzer | 200 | 4 | 4 |
| `dynamic_dns.php` | Advanced > Dynamic DNS | menu-dynamic-dns | 401 | 1 | 5 |
| `firewall_settings_ipv4.php` | Firewall > IPv4 | menu-firewall-ipv4 | 401 | 13 | 5 |
| `firewall_settings_ipv6.php` | Firewall > IPv6 | menu-firewall-ipv6 | 401 | 11 | 5 |
| `front_panel.php` | Hardware > Front Panel | menu-front-panel | 401 | 4 | 4 |
| `hardware.php` | Hardware > System Hardware | menu-system-hardware | 401 | 1 | 3 |
| `lan.php` | Hardware > Ethernet | menu-lan | 401 | 16 | 6 |
| `local_ipv4_configuration.php` | Connection > Local IP Network > IPv4 | menu-local-ip-config-ipv4 | 401 | 9 | 5 |
| `local_ipv6_configuration.php` | Connection > Local IP Network > IPv6 | menu-local-ip-config-ipv6 | 401 | 8 | 5 |
| `mac_bridging.php` | Advanced > MAC Bridging | menu-mac-bridging | 401 | 1 | 6 |
| `managed_devices_edit.php` | Parental Control > Managed Devices > Add Blocked Device | menu-devices | 401 | 26 | 4 |
| `managed_devices.php` | Parental Control > Managed Devices | menu-devices | 401 | 1 | 5 |
| `managed_services_edit.php` | Parental Control > Managed Services > Add Blocked Service | menu-services | 401 | 16 | 4 |
| `managed_services.php` | Parental Control > Managed Services | menu-services | 401 | 2 | 6 |
| `managed_sites_edit.php?block_method=keyword` | Parental Control > Managed Sites > Add Blocked Keyword | menu-sites | 401 | 13 | 4 |
| `managed_sites_edit.php?block_method=url` | Parental Control > Managed Sites > Add Blocked Site | menu-sites | 401 | 13 | 4 |
| `managed_sites.php` | Parental Control > Managed Sites | menu-sites | 401 | 2 | 6 |
| `network_diagnostic_tools.php` | Troubleshooting > Diagnostic Tools | menu-diagnostic-tools | 401 | 29 | 5 |
| `opensource.php` |  |  | 200 | 0 | 0 |
| `parental_reports.php` | Parental Control > Reports | menu-parental-reports | 401 | 3 | 4 |
| `port_forwarding_add.php` | Advanced > Port Forwarding > Add Service | menu-port-forwarding | 401 | 15 | 4 |
| `port_forwarding.php` | Advanced > Port Forwarding | menu-port-forwarding | 401 | 1 | 5 |
| `port_triggering_add.php` | Advanced > Port Triggering > Add Port Trigger | menu-port-triggering | 401 | 7 | 4 |
| `port_triggering.php` | Advanced > Port Triggering | menu-port-triggering | 401 | 1 | 5 |
| `restore_reboot_download.php` |  |  | 401 | 0 | 0 |
| `restore_reboot.php` | Troubleshooting > Restart/Restore | menu-restore-reboot | 401 | 2 | 5 |
| `routing.php` | Advanced > Routing | menu-routing | 401 | 9 | 4 |
| `software.php` | Software | menu-software | 401 | 1 | 4 |
| `static_addresses.php` | Connected Devices > Static Addresses | menu-saddresses | 401 | 3 | 7 |
| `time.php` | Time | menu-time | 401 | 9 | 4 |
| `troubleshooting_logs.php` | Troubleshooting > Logs | menu-logs | 401 | 3 | 4 |
| `wan_configuration.php` | Connection > WAN Configuration | menu-wan-network | 401 | 13 | 7 |
| `wan.php` | Connection > WAN | menu-wan-network | 401 | 1 | 3 |
| `wifi_spectrum_analyzer.php` | Troubleshooting > Wi-Fi Spectrum Analyzer | menu-wifi-spectrum-analyzer | 401 | 2 | 4 |
| `wifi.php` | Hardware > Wireless | menu-wifi | 401 | 1 | 5 |
| `wireless_mac_filtering.php` | Connection > Wi-Fi > MAC Filtering | menu-wifi-config-mac-filter | 401 | 4 | 5 |
| `wireless_network_configuration_edit.php?id=1` | Connection > Wi-Fi > Edit Home 2.4 GHz | menu-wifi-config-networks | 401 | 11 | 5 |
| `wireless_network_configuration_edit.php?id=2` | Connection > Wi-Fi > Edit Home 5 GHz | menu-wifi-config-networks | 401 | 11 | 5 |
| `wireless_network_configuration_edit.php?id=3` | Connection > Wi-Fi > Edit Secondary Home 2.4 GHz | menu-wifi-config-networks | 401 | 11 | 5 |
| `wireless_network_configuration_edit.php?id=4` | Connection > Wi-Fi > Edit Secondary Home 5 GHz | menu-wifi-config-networks | 401 | 11 | 5 |
| `wireless_network_configuration_edit.php?id=7` | Connection > Wi-Fi > Edit  2.4 GHz | menu-wifi-config-networks | 401 | 11 | 5 |
| `wireless_network_configuration_edit.php?id=8` | Connection > Wi-Fi > Edit  5 GHz | menu-wifi-config-networks | 401 | 11 | 5 |
| `wireless_network_configuration_wps.php` | Connection > Wi-Fi > Add Wireless Client | menu-wifi-config-wps | 401 | 4 | 6 |
| `wireless_network_configuration.php` | Connection > Wi-Fi > Networks | menu-wifi-config-networks | 401 | 8 | 4 |
| `wireless_radio_configuration.php?id=1` | Connection > Wi-Fi > 2.4 GHz Radio | menu-wifi-config-radio-1 | 401 | 10 | 4 |
| `wireless_radio_configuration.php?id=2` | Connection > Wi-Fi > 5 GHz Radio | menu-wifi-config-radio-2 | 401 | 15 | 4 |
| `wizard_step1.php` | Home Network Wizard - Step 1 | menu-wizard | 401 | 3 | 5 |
| `wizard_step2.php` | Home Network Wizard - Step 2 | menu-wizard | 401 | 8 | 4 |
| `wizard_step3.php` | Home Network Wizard - Step 3 | menu-wizard | 401 | 6 | 6 |

### Probed but rejected

These answered with the firmware error screen (`URL is invalid! It should not be
modified manually`) or a non-page response — i.e. not real routes:

`managed_sites_edit.php?block_method=time`, `static_addresses_edit.php`, `logout.php`, `wireless_network_configuration_edit.php?id=5`, `wireless_network_configuration_edit.php?id=6`

## Per-page detail

### `account_management.php` — User Account > Account Management

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- `PUT actionHandler/ajaxSet_account_management.php` ← `savePasswordSettings()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[post]
- fields: `CAPTCHA`
- selects: `languageSelector`(6)

### `advanced_services.php` — Advanced > Services

- `PUT actionHandler/ajaxSet_advanced_services.php` ← `openEnableFFSDialog()`
- forms: #?[get], #?[get]
- selects: `languageSelector`(6)

### `alg.php` — Advanced > ALG

- `GET actionHandler/ajaxSet_alg.php`
- `PUT actionHandler/ajaxSet_alg.php`
- fields: `check_all`checkbox, `sip`checkbox, `ftp`checkbox, `tftp`checkbox, `pptp`checkbox, `h323`checkbox, `irc`checkbox, `rtsp`checkbox
- selects: `languageSelector`(6)

### `at_a_glance.php` — Summary

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- `PUT actionHandler/ajax_at_a_glance.php` ← `updateLanMode()`
- `PUT actionHandler/ajaxSet_product_registration.php` ← `updateRegistrationStatus()`
- selects: `languageSelector`(6)

### `connected_devices.php` — Connected Devices > Devices

- `GET actionHandler/ajaxSet_connected_devices.php`
- `POST actionHandler/ajaxSet_static_addresses.php`
- `DELETE actionHandler/ajaxSet_static_addresses.php`
- `PUT actionHandler/ajaxSet_connected_devices.php`
- `PUT actionHandler/ajaxSet_wireless_network_configuration.php` ← `switchHostNameElement()`
- forms: #pageForm[get]
- fields: `edit_host`, `true`=" + $(element).text() +"
- selects: `languageSelector`(6)

### `connection_status.php` — Connection > Status

- no page-specific endpoints (static view)
- selects: `languageSelector`(6)

### `device_discovery.php` — Advanced > Device Discovery

- `PUT actionHandler/ajaxSet_UPnP_configuration.php` ← `init()`
- forms: #pageForm[get]
- fields: `period`number=30, `live`number=5
- selects: `languageSelector`(6)

### `dmz.php` — Advanced > DMZ

- `PUT actionHandler/ajaxSet_DMZ_configuration.php`
- forms: #pageForm[get]
- selects: `languageSelector`(6)

### `docsis_rf_spectrum_analyzer.php` — Troubleshooting > DOCSIS Spectrum Analyzer

- `GET actionHandler/ajax_docsis_spectrum_analyzer.php` ← `getSpectrumDataGraph()`
- fields: `centerSeq`=500, `widthSeq`=1000, `spectrumUpdate`checkbox=spectrumUpdate
- selects: `languageSelector`(6)

### `dynamic_dns.php` — Advanced > Dynamic DNS

- `DELETE actionHandler/ajax_ddns.php` ← `setupDeleteConfirmDialogs()`
- `PUT actionHandler/ajax_ddns.php` ← `enableHandler()`
- forms: #?[post]
- selects: `languageSelector`(6)

### `firewall_settings_ipv4.php` — Firewall > IPv4

- `PUT actionHandler/ajaxSet_firewall_config.php` ← `saveFirewall()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #?[get]
- fields: `restore_factory_settings`hidden=false, `firewall_level_maximum`radio=High, `firewall_level_typical`radio=Medium, `firewall_level_minimum`radio=Low, `firewall_level_custom`radio=Custom, `block_http`checkbox, `block_icmp`checkbox, `block_multicast`checkbox, `block_peer`checkbox, `block_ident`checkbox, `disable_firewall`checkbox, `CAPTCHA`
- selects: `languageSelector`(6)

### `firewall_settings_ipv6.php` — Firewall > IPv6

- `PUT actionHandler/ajaxSet_firewall_config_v6.php` ← `saveFirewall()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #?[get]
- fields: `restore_factory_settings`hidden=false, `firewall_level_default`radio=Default, `firewall_level_custom`radio=Custom, `block_http`checkbox, `block_icmp`checkbox, `block_multicast`checkbox, `block_peer`checkbox, `block_ident`checkbox, `disable_firewall`checkbox, `CAPTCHA`
- selects: `languageSelector`(6)

### `front_panel.php` — Hardware > Front Panel

- `PUT actionHandler/ajax_front_panel.php`
- forms: #pageForm[get]
- fields: `lighting_mode_normal`radio=normal, `lighting_mode_off_except_alerts`radio=off-except-alerts, `lighting_mode_off_always`radio=off-always
- selects: `languageSelector`(6)

### `hardware.php` — Hardware > System Hardware

- no page-specific endpoints (static view)
- selects: `languageSelector`(6)

### `lan.php` — Hardware > Ethernet

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- `PUT actionHandler/ajaxSet_hardware_lan.php` ← `saveInterfaceSettings()`
- fields: `auto_config1`checkbox, `auto_config2`checkbox, `auto_config3`checkbox, `auto_config4`checkbox, `auto_config7`checkbox
- selects: `languageSelector`(6), `maxBitRateOptions1`(3), `duplexModeOptions1`(2), `maxBitRateOptions2`(3), `duplexModeOptions2`(2), `maxBitRateOptions3`(3), `duplexModeOptions3`(2), `maxBitRateOptions4`(3), `duplexModeOptions4`(2), `maxBitRateOptions7`(3), `duplexModeOptions7`(2)

### `local_ipv4_configuration.php` — Connection > Local IP Network > IPv4

- `PUT actionHandler/ajaxSet_IPv4_configuration.php`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[post]
- fields: `cidr`, `dhcp_enable`checkbox, `ipv4_dhcp_lease_time_amount`, `enableIPv4DNSProxy`checkbox, `ipv4DnsDhcpSettings`radio, `ipv4DnsStaticSettings`radio, `CAPTCHA`
- selects: `languageSelector`(6), `ipv4_dhcp_lease_time_measure`(6)

### `local_ipv6_configuration.php` — Connection > Local IP Network > IPv6

- `PUT actionHandler/ajaxSet_IPv6_configuration.php` ← `validate_v6addr_pool()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageFormV6[post]
- fields: `Stateful`checkbox=Stateful, `prefix_length_begin`=64(disabled), `prefix_length_end`=64(disabled), `enableIPv6DNSProxy`checkbox, `ipv6DnsDhcpSettings`radio, `ipv6DnsStaticSettings`radio, `CAPTCHA`
- selects: `languageSelector`(6)

### `mac_bridging.php` — Advanced > MAC Bridging

- `PUT actionHandler/ajaxSet_mac_bridging.php`
- `POST actionHandler/ajaxSet_mac_bridging.php` ← `addMacBridgingDevice()`
- `DELETE actionHandler/ajaxSet_mac_bridging.php` ← `deleteNatDevices()`
- forms: #deviceForm[get], #rangeForm[get]
- selects: `languageSelector`(6)

### `managed_devices_edit.php` — Parental Control > Managed Devices > Add Blocked Device

- `POST actionHandler/ajax_managed_devices.php` ← `saveChanges()`
- forms: #pageForm[post]
- fields: `30:13:8b:07:17:dd`radio=HPI0717DC, `74:d6:37:99:d8:79`radio=amazon-4288dd474, `9c:da:a8:56:ab:38`radio=Daniels-iPhone, `a8:93:4a:66:4c:2f`radio=Unknown, `b2:47:fa:32:39:26`radio=iPhone, `22:c4:62:9b:28:e8`radio=Unknown, `a6:be:f4:80:21:a5`radio=iPhone, `92:fa:fa:4a:d8:c4`radio=Mac, `a6:78:a1:cf:86:d7`radio=Watch, `3E:56:B3:C5:0F:29`radio=iPad, `A0:9A:8E:6F:49:FA`radio=MacBook-Air, `custom`radio=custom, `computer_name`, `mac_address`, `monday`checkbox=Mon, `tuesday`checkbox=Tue, `wednesday`checkbox=Wed, `thursday`checkbox=Thu, `friday`checkbox=Fri, `saturday`checkbox=Sat, `sunday`checkbox=Sun
- selects: `languageSelector`(6), `time_start_hour`(24), `time_start_minute`(5), `time_end_hour`(24), `time_end_minute`(5)

### `managed_devices.php` — Parental Control > Managed Devices

- `PUT actionHandler/ajax_managed_devices.php` ← `updateManagedDeviceTable()`
- `DELETE actionHandler/ajax_managed_devices.php` ← `removeManagedDevice()`
- selects: `languageSelector`(6)

### `managed_services_edit.php` — Parental Control > Managed Services > Add Blocked Service

- `POST actionHandler/ajax_managed_services.php` ← `updateBlockTimeVisibility()`
- forms: #pageForm[post]
- fields: `user_defined_service`, `start_port`, `end_port`, `monday`checkbox=Mon, `tuesday`checkbox=Tue, `wednesday`checkbox=Wed, `thursday`checkbox=Thu, `friday`checkbox=Fri, `saturday`checkbox=Sat, `sunday`checkbox=Sun
- selects: `languageSelector`(6), `protocol`(3), `time_start_hour`(24), `time_start_minute`(5), `time_end_hour`(24), `time_end_minute`(5)

### `managed_services.php` — Parental Control > Managed Services

- `PUT actionHandler/ajaxSet_trust_computer.php`
- `DELETE actionHandler/ajax_managed_services.php`
- `PUT actionHandler/ajax_managed_services.php`
- forms: #?[post]
- fields: `update_trusted_computers`hidden=true
- selects: `languageSelector`(6)

### `managed_sites_edit.php?block_method=keyword` — Parental Control > Managed Sites > Add Blocked Keyword

- `POST actionHandler/ajax_managed_sites.php` ← `updateBlockTimeVisibility()`
- forms: #pageForm[get]
- fields: `keyword`, `monday`checkbox=Mon, `tuesday`checkbox=Tue, `wednesday`checkbox=Wed, `thursday`checkbox=Thu, `friday`checkbox=Fri, `saturday`checkbox=Sat, `sunday`checkbox=Sun
- selects: `languageSelector`(6), `time_start_hour`(24), `time_start_minute`(5), `time_end_hour`(24), `time_end_minute`(5)

### `managed_sites_edit.php?block_method=url` — Parental Control > Managed Sites > Add Blocked Site

- `POST actionHandler/ajax_managed_sites.php` ← `updateBlockTimeVisibility()`
- forms: #pageForm[get]
- fields: `url`, `monday`checkbox=Mon, `tuesday`checkbox=Tue, `wednesday`checkbox=Wed, `thursday`checkbox=Thu, `friday`checkbox=Fri, `saturday`checkbox=Sat, `sunday`checkbox=Sun
- selects: `languageSelector`(6), `time_start_hour`(24), `time_start_minute`(5), `time_end_hour`(24), `time_end_minute`(5)

### `managed_sites.php` — Parental Control > Managed Sites

- `PUT actionHandler/ajaxSet_trust_computer.php`
- `DELETE actionHandler/ajax_managed_sites.php`
- `PUT actionHandler/ajax_managed_sites.php`
- forms: #?[post], #?[post]
- fields: `update_trusted_computers`hidden=true
- selects: `languageSelector`(6)

### `network_diagnostic_tools.php` — Troubleshooting > Diagnostic Tools

- `GET actionHandler/ajax_network_diagnostic_tools.php` ← `showConnectivityDialog()`, `requestTraceroute()`
- `PUT actionHandler/ajax_network_diagnostic_tools.php` ← `cancelTrace()`
- forms: #pageForm1[post], #pageForm2[post], #pageForm3[post], #pageForm4[post]
- fields: `destination_address`=www.commscope.com, `ipv4_address_1`, `ipv4_address_2`, `ipv4_address_3`, `ipv4_address_4`, `ipv6_address_1`, `ipv6_address_2`, `ipv6_address_3`, `ipv6_address_4`, `ipv6_address_5`, `ipv6_address_6`, `ipv6_address_7`, `ipv6_address_8`, `trace_ipv4_address_1`, `trace_ipv4_address_2`, `trace_ipv4_address_3`, `trace_ipv4_address_4`, `trace_ipv6_address_1`, `trace_ipv6_address_2`, `trace_ipv6_address_3`, `trace_ipv6_address_4`, `trace_ipv6_address_5`, `trace_ipv6_address_6`, `trace_ipv6_address_7`, `trace_ipv6_address_8`
- selects: `languageSelector`(6), `count`(4)

### `opensource.php`

- no page-specific endpoints (static view)

### `parental_reports.php` — Parental Control > Reports

- `GET actionHandler/ajax_parental_reports.php`
- forms: #?[get]
- selects: `languageSelector`(6), `report_type`(4), `time_frame`(5)

### `port_forwarding_add.php` — Advanced > Port Forwarding > Add Service

- `POST actionHandler/ajax_port_forwarding.php`
- forms: #pageForm[post]
- fields: `service_name`, `internal_start_port`, `internal_end_port`, `external_start_port`, `external_end_port`, `add-0`radio=add, `add-1`radio=add, `add-2`radio=add, `add-3`radio=add, `add-6`radio=add, `add-9`radio=add, `add-10`radio=add
- selects: `languageSelector`(6), `common_services`(8), `service_type`(3)

### `port_forwarding.php` — Advanced > Port Forwarding

- `PUT actionHandler/ajax_port_forwarding.php`
- `DELETE actionHandler/ajax_port_forwarding.php` ← `removePortMapping()`
- selects: `languageSelector`(6)

### `port_triggering_add.php` — Advanced > Port Triggering > Add Port Trigger

- `POST actionHandler/ajax_port_triggering.php`
- forms: #pageForm[post]
- fields: `service_name`, `from_start_port`, `from_end_port`, `to_start_port`, `to_end_port`
- selects: `languageSelector`(6), `service_type`(3)

### `port_triggering.php` — Advanced > Port Triggering

- `DELETE actionHandler/ajax_port_triggering.php` ← `setupDeleteConfirmDialogs()`
- `PUT actionHandler/ajax_port_triggering.php` ← `setupDeleteConfirmDialogs()`
- forms: #?[post]
- selects: `languageSelector`(6)

### `restore_reboot_download.php`

- **binary download** — `attachment; filename="backup_20261128014512.cfg"` (see Config backup)

### `restore_reboot.php` — Troubleshooting > Restart/Restore

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`, `setResetInfo()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- forms: #?[get]
- `POST restore_reboot_upload.php` ← `#upload-config` (`uploadFileToServer`, multipart `backup_config`)
- every destructive button funnels through `setResetInfo()` → `ajaxSet_Reset_Restore.php` — `#btn2` restart/wifi, `#btn3` restart/wifi-router, `#btn4` restore/wifi, `#btn5` restore/gateway, `#btn6` **restore/password (password back to the factory default)**
- fields: `upload-config-file`file
- selects: `languageSelector`(6)

### `routing.php` — Advanced > Routing

- `PUT actionHandler/ajaxSet_RIP_configuration.php`
- forms: #pageForm[post]
- fields: `update_interval`, `authentication_key`password(disabled), `authentication_id`(disabled)
- selects: `languageSelector`(6), `interface_name`(2), `send_version`(3), `receive_version`(4), `default_metric`(15), `authentication_type`(3)

### `software.php` — Software

- `PUT actionHandler/ajaxSet_product_registration.php`
- selects: `languageSelector`(6)

### `static_addresses.php` — Connected Devices > Static Addresses

- `PUT actionHandler/ajaxSet_static_addresses.php` ← `openEditDialog()`
- `POST actionHandler/ajaxSet_static_addresses.php` ← `openEditDialog()`
- `GET actionHandler/ajaxSet_static_addresses.php`
- `DELETE actionHandler/ajaxSet_static_addresses.php`
- forms: #pageForm[get]
- fields: `edit_host`
- selects: `languageSelector`(6)

### `time.php` — Time

- `PUT actionHandler/ajax_time.php` ← `saveTimeSettings()`
- fields: `timeServer1`=0.us.pool.ntp.org, `timeServer2`=1.us.pool.ntp.org, `timeServer3`=time.windows.com, `AutomaticTZ`radio, `ManualTZ`radio
- selects: `languageSelector`(6), `timeZoneSelector`(12), `timeFormatSelector`(2), `dateFormatSelector`(3)

### `troubleshooting_logs.php` — Troubleshooting > Logs

- `GET actionHandler/ajax_troubleshooting_logs.php`
- forms: #?[get]
- selects: `languageSelector`(6), `log_type`(3), `time_frame`(5)

### `wan_configuration.php` — Connection > WAN Configuration

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- `PUT actionHandler/ajaxSet_wan_ip_configuration.php` ← `saveChanges()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[post]
- fields: `remoteNetworkSSID`, `DhcpSettings`radio, `StaticSettings`radio, `ipv4HostName`=arrisatom, `ipv4DomainName`, `DnsDhcpSettings`radio, `DnsStaticSettings`radio, `CAPTCHA`, `anyWanMode`radio=disabled, `anyWanMode`radio=Ethernet
- selects: `languageSelector`(6), `remoteNetworkBand`(2), `remoteNetworkSecurity`(4)

### `wan.php` — Connection > WAN

- no page-specific endpoints (static view)
- selects: `languageSelector`(6)

### `wifi_spectrum_analyzer.php` — Troubleshooting > Wi-Fi Spectrum Analyzer

- `POST actionHandler/ajax_wifi_spectrum_analyser.php` ← `startScanning()`
- selects: `languageSelector`(6), `frequency`(4)

### `wifi.php` — Hardware > Wireless

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- selects: `languageSelector`(6)

### `wireless_mac_filtering.php` — Connection > Wi-Fi > MAC Filtering

- `GET actionHandler/ajaxSet_wireless_network_configuration.php`
- `PUT actionHandler/ajaxSet_wireless_network_configuration.php` ← `saveFilter()`
- fields: `device_name`
- selects: `languageSelector`(6), `mac_ssid`(6), `filtering_mode`(3)

### `wireless_network_configuration_edit.php?id=1` — Connection > Wi-Fi > Edit Home 2.4 GHz

- `PUT actionHandler/ajaxSet_wireless_network_configuration_edit.php` ← `click_save()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `network_name`=G36-A1B2, `broadcastSSID`checkbox, `enableWMM`checkbox, `CAPTCHA`, `path3`radio=WPA3-Personal, `path4`radio=WPA3-Personal-Transition, `path2`radio=WPA2-Personal, `path1`radio=WPA-WPA2-Personal, `path5`radio=None
- selects: `languageSelector`(6), `security`(5)

### `wireless_network_configuration_edit.php?id=2` — Connection > Wi-Fi > Edit Home 5 GHz

- `PUT actionHandler/ajaxSet_wireless_network_configuration_edit.php` ← `click_save()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `network_name`=G36-A1B2-5G, `broadcastSSID`checkbox, `enableWMM`checkbox, `CAPTCHA`, `path3`radio=WPA3-Personal, `path4`radio=WPA3-Personal-Transition, `path2`radio=WPA2-Personal, `path1`radio=WPA-WPA2-Personal, `path5`radio=None
- selects: `languageSelector`(6), `security`(5)

### `wireless_network_configuration_edit.php?id=3` — Connection > Wi-Fi > Edit Secondary Home 2.4 GHz

- `PUT actionHandler/ajaxSet_wireless_network_configuration_edit.php` ← `click_save()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `network_name`=G36-A1B2-2, `broadcastSSID`checkbox, `enableWMM`checkbox, `CAPTCHA`, `path3`radio=WPA3-Personal, `path4`radio=WPA3-Personal-Transition, `path2`radio=WPA2-Personal, `path1`radio=WPA-WPA2-Personal, `path5`radio=None
- selects: `languageSelector`(6), `security`(5)

### `wireless_network_configuration_edit.php?id=4` — Connection > Wi-Fi > Edit Secondary Home 5 GHz

- `PUT actionHandler/ajaxSet_wireless_network_configuration_edit.php` ← `click_save()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `network_name`=G36-A1B2-5G-2, `broadcastSSID`checkbox, `enableWMM`checkbox, `CAPTCHA`, `path3`radio=WPA3-Personal, `path4`radio=WPA3-Personal-Transition, `path2`radio=WPA2-Personal, `path1`radio=WPA-WPA2-Personal, `path5`radio=None
- selects: `languageSelector`(6), `security`(5)

### `wireless_network_configuration_edit.php?id=7` — Connection > Wi-Fi > Edit  2.4 GHz

- `PUT actionHandler/ajaxSet_wireless_network_configuration_edit.php` ← `click_save()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `network_name`=G36Guest-A1B2, `broadcastSSID`checkbox, `enableWMM`checkbox, `CAPTCHA`, `path3`radio=WPA3-Personal, `path4`radio=WPA3-Personal-Transition, `path2`radio=WPA2-Personal, `path1`radio=WPA-WPA2-Personal, `path5`radio=None
- selects: `languageSelector`(6), `security`(5)

### `wireless_network_configuration_edit.php?id=8` — Connection > Wi-Fi > Edit  5 GHz

- `PUT actionHandler/ajaxSet_wireless_network_configuration_edit.php` ← `click_save()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `network_name`=G36Guest-A1B2-5G, `broadcastSSID`checkbox, `enableWMM`checkbox, `CAPTCHA`, `path3`radio=WPA3-Personal, `path4`radio=WPA3-Personal-Transition, `path2`radio=WPA2-Personal, `path1`radio=WPA-WPA2-Personal, `path5`radio=None
- selects: `languageSelector`(6), `security`(5)

### `wireless_network_configuration_wps.php` — Connection > Wi-Fi > Add Wireless Client

- `PUT actionHandler/ajaxSet_wps_config.php`
- `POST actionHandler/ajaxSet_wps_config.php` ← `showWpsInProgress()`
- `DELETE actionHandler/ajaxSet_wps_config.php` ← `showWpsInProgress()`
- fields: `pair_method_push`radio=PushButton, `pair_method_pin`radio=PIN, `pin_number`
- selects: `languageSelector`(6)

### `wireless_network_configuration.php` — Connection > Wi-Fi > Networks

- `PUT actionHandler/ajaxSet_wireless_network_configuration.php` ← `getNetworkConfig()`
- fields: `isolationEnable_home`checkbox, `isolationEnable_home2`checkbox, `isolationEnable_guest`checkbox, `ATM_disabled`radio=disabled, `ATM_enabled`radio=enabled, `BS_disabled`radio=disabled, `BS_enabled`radio=enabled
- selects: `languageSelector`(6)

### `wireless_radio_configuration.php?id=1` — Connection > Wi-Fi > 2.4 GHz Radio

- `PUT actionHandler/ajaxSet_wireless_network_configuration.php` ← `saveConfig()`
- fields: `channel_manual`radio=manual, `channel_automatic`radio=auto, `channel_bandwidth20`radio=20MHz, `channel_bandwidth40`radio=40MHz, `channel_bandwidthauto`radio=Auto
- selects: `languageSelector`(6), `wireless_mode`(4), `transmit_power`(5), `channel_number`(11), `auto_channel_number`(1)

### `wireless_radio_configuration.php?id=2` — Connection > Wi-Fi > 5 GHz Radio

- `PUT actionHandler/ajaxSet_wireless_network_configuration.php` ← `saveConfig()`
- fields: `DFS_disabled`radio=disabled, `DFS_enabled`radio=enabled, `channel_manual`radio=manual, `channel_automatic`radio=auto, `autoSelectDFSChannels`checkbox, `showDFSChannels`checkbox, `channel_bandwidth20`radio=20MHz, `channel_bandwidth40`radio=40MHz, `channel_bandwidth80`radio=80MHz, `channel_bandwidthauto`radio=Auto
- selects: `languageSelector`(6), `wireless_mode`(4), `transmit_power`(5), `channel_number`(9), `auto_channel_number`(1)

### `wizard_step1.php` — Home Network Wizard - Step 1

- `PUT actionHandler/ajaxSet_wizard_step1.php` ← `next_step()`
- `GET purecaptcha_txt.php?pwd=<ms>` ← `speakCaptcha()`
- forms: #pageForm[get]
- fields: `previous_step`=step1, `CAPTCHA`
- selects: `languageSelector`(6)

### `wizard_step2.php` — Home Network Wizard - Step 2

- `PUT actionHandler/ajaxSet_wizard_step2.php` ← `click_save()`
- forms: #pageForm[get]
- fields: `network_name`=G36-A1B2, `network_password`=012345678901, `network_name1`=G36-A1B2-5G, `network_password1`=012345678901, `previous_step`=step2
- selects: `languageSelector`(6), `security`(5), `security1`(5)

### `wizard_step3.php` — Home Network Wizard - Step 3

- `PUT actionHandler/ajaxSet_Reset_Restore.php` ← `reboot()`
- `GET actionHandler/ajaxSet_mta_Line_Diagnostics.php` ← `performMtaReset()`
- `PUT actionHandler/ajaxSet_wizard_step3.php` ← `clickSave()`
- fields: `AutomaticTZ`radio, `ManualTZ`radio
- selects: `languageSelector`(6), `timeZoneSelector`(12), `timeFormatSelector`(2), `dateFormatSelector`(3)

