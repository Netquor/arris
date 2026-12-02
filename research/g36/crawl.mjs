#!/usr/bin/env node
/**
 * crawl.mjs — map the SURFboard admin UI.
 *
 * Two passes:
 *   1. authenticated  — walk every page, record title, forms/fields, and every
 *                       actionHandler endpoint (method + triggering JS function)
 *   2. anonymous      — request each page with no session, to record the real
 *                       auth gate (401 / redirect / 200)
 *
 * Outputs:
 *   surfboard-admin-ui-map.json   machine-readable inventory
 *   surfboard-admin-ui-map.md     human-readable map
 *
 * Usage: node crawl.mjs [--verbose] [--out <dir>]
 */

import fs from 'node:fs';
import path from 'node:path';
import { Gateway, readPassword } from './wizard.mjs';

const argv = process.argv.slice(2);
const OUT_DIR = argv.includes('--out') ? argv[argv.indexOf('--out') + 1] : '.';
const VERBOSE = argv.includes('--verbose');

// Nav links + wizard + dynamic pages discovered previously + likely variants.
const SEED = [
  'at_a_glance.php',
  'connection_status.php',
  'wan.php',
  'wan_configuration.php',
  'local_ipv4_configuration.php',
  'local_ipv6_configuration.php',
  'wireless_network_configuration.php',
  ...[1, 2, 3, 4, 7, 8].map((id) => `wireless_network_configuration_edit.php?id=${id}`),
  'wireless_network_configuration_wps.php',
  'wireless_radio_configuration.php?id=1',
  'wireless_radio_configuration.php?id=2',
  'wireless_mac_filtering.php',
  'firewall_settings_ipv4.php',
  'firewall_settings_ipv6.php',
  'software.php',
  'hardware.php',
  'lan.php',
  'wifi.php',
  'front_panel.php',
  'time.php',
  'connected_devices.php',
  'static_addresses.php',
  'managed_sites.php',
  'managed_services.php',
  'managed_devices.php',
  'parental_reports.php',
  'port_forwarding.php',
  'port_triggering.php',
  'dmz.php',
  'alg.php',
  'routing.php',
  'dynamic_dns.php',
  'device_discovery.php',
  'mac_bridging.php',
  'advanced_services.php',
  'troubleshooting_logs.php',
  'network_diagnostic_tools.php',
  'wifi_spectrum_analyzer.php',
  'docsis_rf_spectrum_analyzer.php',
  'restore_reboot.php',
  'restore_reboot_download.php',
  'account_management.php',
  'wizard_step1.php',
  'wizard_step2.php',
  'wizard_step3.php',
  'opensource.php',
  // plausible edit/add variants not reachable by static <a href>
  'managed_sites_edit.php?block_method=url',
  'managed_sites_edit.php?block_method=keyword',
  'managed_sites_edit.php?block_method=time',
  'managed_services_edit.php',
  'managed_devices_edit.php',
  'port_forwarding_add.php',
  'port_triggering_add.php',
  'static_addresses_edit.php',
  'logout.php',
];

const MAX_PAGES = 120;

// --- parsing helpers --------------------------------------------------------

function attrs(s) {
  const out = {};
  for (const m of s.matchAll(/([A-Za-z_:][-A-Za-z0-9_:.]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?/g)) {
    out[m[1].toLowerCase()] = m[2] ?? m[3] ?? m[4] ?? true;
  }
  return out;
}

function extractWrappers(html) {
  const methods = {};
  for (const name of ['updateServerRecord', 'createServerRecord', 'readServerRecord', 'deleteServerRecord']) {
    const i = html.indexOf(`function ${name}`);
    if (i < 0) continue;
    const m = html.slice(i, i + 600).match(/communicateToServer\(\s*"(\w+)"/);
    methods[name] = m ? m[1] : '?';
  }
  return methods;
}

/** Nearest preceding `function name(` — which UI action triggers this call. */
function enclosingFunction(html, index) {
  const before = html.slice(Math.max(0, index - 4000), index);
  let name = null;
  for (const m of before.matchAll(/function\s+([A-Za-z0-9_$]+)\s*\(/g)) name = m[1];
  if (!name) return null;
  if (/^(update|create|read|delete)ServerRecord$|^communicateToServer$|^encryptParametersIfNeeded$/.test(name)) return null;
  return name;
}

function normaliseUrl(url) {
  let u = String(url).replace(/^\.?\//, '');
  // `"purecaptcha_txt.php?" + pwd` → make the query explicit
  if (/^purecaptcha_txt\.php\?$/.test(u)) u = 'purecaptcha_txt.php?pwd=<ms>';
  return u;
}

function extractEndpoints(html) {
  const wrappers = extractWrappers(html);
  const found = new Map();

  const add = (method, url, index) => {
    if (!url) return;
    const clean = normaliseUrl(url);
    if (!/^(actionHandler\/|purecaptcha)/i.test(clean)) return;
    const key = `${method} ${clean}`;
    if (!found.has(key)) found.set(key, { method, url: clean, via: new Set(), triggers: new Set() });
    const e = found.get(key);
    e.via.add('record-wrapper');
    const fn = enclosingFunction(html, index);
    if (fn) e.triggers.add(fn);
  };

  for (const m of html.matchAll(/(update|create|read|delete)ServerRecord\(\s*"([^"]+)"/g)) {
    add(wrappers[`${m[1]}ServerRecord`] ?? '?', m[2], m.index);
  }

  for (const m of html.matchAll(/communicateToServer\(\s*"(\w+)"\s*,\s*"([^"]+)"/g)) {
    const method = m[1].toUpperCase();
    const url = normaliseUrl(m[2]);
    const key = `${method} ${url}`;
    if (!found.has(key)) found.set(key, { method, url, via: new Set(), triggers: new Set() });
    found.get(key).via.add('direct');
  }

  for (const m of html.matchAll(/\$\.ajax\(\s*\{([\s\S]{0,400}?)\}\s*\)/g)) {
    const type = m[1].match(/type:\s*"(\w+)"/);
    const url = m[1].match(/url:\s*"([^"]+)"/);
    if (!type || !url) continue;
    const method = type[1].toUpperCase();
    const clean = normaliseUrl(url[1]);
    if (!/^(actionHandler\/|purecaptcha)/i.test(clean)) continue;
    const key = `${method} ${clean}`;
    if (!found.has(key)) found.set(key, { method, url: clean, via: new Set(), triggers: new Set() });
    const e = found.get(key);
    e.via.add('jquery');
    const fn = enclosingFunction(html, m.index);
    if (fn) e.triggers.add(fn);
  }

  return [...found.values()].map((e) => ({ method: e.method, url: e.url, via: [...e.via], triggers: [...e.triggers] }));
}

function extractFields(html) {
  const inputs = [];
  for (const m of html.matchAll(/<input\b([^>]*)>/gi)) {
    const a = attrs(m[1]);
    if (!a.id && !a.name) continue;
    if (['button', 'submit', 'reset', 'image'].includes(String(a.type))) continue;
    const type = String(a.type ?? 'text').toLowerCase();
    inputs.push({
      id: a.id ?? a.name ?? '',
      type,
      name: a.name ?? null,
      value: type === 'password' ? (a.value ? '[set]' : '') : (a.value ?? null),
      checked: 'checked' in a,
      disabled: 'disabled' in a,
      maxlength: a.maxlength ? Number(a.maxlength) : null,
    });
  }

  const selects = [];
  for (const m of html.matchAll(/<select\b([^>]*)>([\s\S]*?)<\/select>/gi)) {
    const a = attrs(m[1]);
    const options = [];
    for (const o of m[2].matchAll(/<option\b([^>]*)>([\s\S]*?)<\/option>/gi)) {
      const oa = attrs(o[1]);
      options.push({ value: oa.value ?? '', label: o[2].replace(/<[^>]+>/g, '').trim().slice(0, 60), selected: 'selected' in oa });
    }
    selects.push({ id: a.id ?? a.name ?? '', name: a.name ?? null, options });
  }

  const textareas = [...html.matchAll(/<textarea\b([^>]*)>/gi)]
    .map((m) => attrs(m[1]))
    .map((a) => ({ id: a.id ?? a.name ?? '' }))
    .filter((t) => t.id);

  return { inputs, selects, textareas };
}

function extractTitle(html) {
  const h1 = html.match(/<h1[^>]*id="pageHeading"[^>]*>([\s\S]*?)<\/h1>/i);
  if (h1 && h1[1].trim()) return h1[1].replace(/<[^>]+>/g, '').trim();
  const init = html.match(/arris\.page\.init\(\s*"([^"]*)"/);
  if (init && init[1]) return init[1].replace(/^Gateway > /, '').trim();
  return '';
}

function extractMenuId(html) {
  const m = html.match(/arris\.page\.init\(\s*"[^"]*"\s*,\s*"([^"]+)"/);
  return m ? m[1] : null;
}

/** Small generic pages are the firmware's own error / login screens. */
function classify(html, status, location) {
  if (status === 401) return 'gated';
  if (status === 302 && /login\.php/.test(location ?? '')) return 'gated';
  if (status !== 200) return 'error';
  if (/URL is invalid! It should not be modified manually/.test(html)) return 'error';
  if (html.length < 4000 && !/id="pageHeading"/.test(html)) return 'error';
  return 'page';
}

// --- crawl ------------------------------------------------------------------

async function main() {
  const gw = new Gateway({ verbose: VERBOSE });
  console.log('logging in...');
  const login = await gw.login(readPassword(), { force: true });
  if (!login.ok) {
    console.error(`login failed: ${login.reason}`);
    process.exit(1);
  }
  console.log(`logged in${login.overtook ? ' (took over an active session)' : ''}\n`);

  const queue = [...SEED];
  const seen = new Set();
  const pages = [];

  /// Pass 1 — authenticated walk (also discovers links)
  while (queue.length && pages.length < MAX_PAGES) {
    const target = queue.shift();
    if (seen.has(target)) continue;
    seen.add(target);

    const res = await gw.get(`/${target}`, { redirect: 'manual' });
    const html = res.text;
    const kind = classify(html, res.status, res.location);

    const record = {
      page: target,
      status: res.status,
      kind,
      location: res.location ?? null,
      title: null,
      menuId: null,
      unauthStatus: null,
      forms: [],
      inputs: [],
      selects: [],
      textareas: [],
      endpoints: [],
      links: [],
      contentType: res.headers.get('content-type'),
      contentDisposition: res.headers.get('content-disposition'),
      contentLength: res.headers.get('content-length') ? Number(res.headers.get('content-length')) : null,
      bytes: Buffer.byteLength(html, 'utf8'),
    };

    if (kind === 'page') {
      record.title = extractTitle(html);
      record.menuId = extractMenuId(html);
      record.forms = [...html.matchAll(/<form\b([^>]*)>/gi)].map((m) => {
        const a = attrs(m[1]);
        return { id: a.id ?? '', action: a.action ?? '', method: (a.method ?? 'get').toLowerCase() };
      });
      record.endpoints = extractEndpoints(html);
      Object.assign(record, extractFields(html));

      const links = new Set();
      for (const m of html.matchAll(/<a[^>]*href="([^"#]+\.php[^"]*)"/gi)) {
        const href = m[1];
        if (/^(https?:|javascript:)/i.test(href)) continue;
        links.add(href.replace(/^\.?\//, ''));
      }
      record.links = [...links];
      for (const l of record.links) if (!seen.has(l)) queue.push(l);
    }

    pages.push(record);
    console.log(`  ${String(pages.length).padStart(2)}. ${target.padEnd(46)} ${kind.padEnd(6)} ${record.title ?? ''}`);
    await new Promise((r) => setTimeout(r, 100));
  }

  /// Pass 2 — anonymous gate probe (separate client, no login)
  console.log('\nprobing auth gate anonymously...');
  for (const p of pages) {
    const anon = new Gateway({ verbose: false });
    const res = await anon.get(`/${p.page}`, { redirect: 'manual' });
    p.unauthStatus = res.status === 302 && /login\.php/.test(res.location ?? '') ? 302 : res.status;
    await new Promise((r) => setTimeout(r, 40));
  }
  console.log('  done');

  const hb = await gw.heartbeat();

  const report = {
    generatedAt: new Date().toISOString(),
    base: gw.base,
    sessionAliveAtEnd: hb.active,
    pageCount: pages.length,
    pages,
  };

  fs.mkdirSync(OUT_DIR, { recursive: true });
  const jsonPath = path.join(OUT_DIR, 'surfboard-admin-ui-map.json');
  fs.writeFileSync(jsonPath, `${JSON.stringify(report, null, 2)}\n`);
  const mdPath = path.join(OUT_DIR, 'surfboard-admin-ui-map.md');
  fs.writeFileSync(mdPath, renderMarkdown(report));

  console.log(`\nwrote ${jsonPath}`);
  console.log(`wrote ${mdPath}`);
  console.log(`session alive at end: ${hb.active}`);
  await gw.logout();
  console.log('logged out');
}

// --- markdown ---------------------------------------------------------------

const NAV = [
  ['Gateway', ['Summary']],
  ['Connection', ['Status', 'WAN', 'WAN Configuration', 'Local IP Network › IPv4', 'Local IP Network › IPv6']],
  ['Wi-Fi', ['Networks', '2.4 GHz Radio', '5 GHz Radio', 'MAC Filtering', 'WPS']],
  ['Firewall', ['IPv4', 'IPv6']],
  ['Software', ['System Hardware', 'Ethernet', 'Wireless', 'Front Panel', 'Time', 'Wizard']],
  ['Connected Devices', ['Devices', 'Static Addresses']],
  ['Parental Control', ['Managed Sites', 'Managed Services', 'Managed Devices', 'Reports']],
  ['Advanced', ['Port Forwarding', 'Port Triggering', 'DMZ', 'ALG', 'Routing', 'Dynamic DNS', 'Device Discovery', 'MAC Bridging', 'Services']],
  ['Troubleshooting', ['Logs', 'Diagnostic Tools', 'Wi-Fi Spectrum Analyzer', 'DOCSIS Spectrum Analyzer', 'Restart/Restore']],
  ['User Account', ['Account Management']],
];

const NOTES = {
  'restore_reboot_download.php':
    'Downloads the full gateway config as `backup_<YYYYMMDDHHMMSS>.cfg` (OpenSSL `Salted__` envelope: ' +
    '8-byte salt + AES-CBC ciphertext). Auth-gated. See "Config backup" below.',
  'account_management.php': 'Changes the admin password (`{old_password,new_password,__captcha}`). Its captcha is not machine-readable once the gateway is configured, so this flow needs OCR.',
  'restore_reboot_upload.php': '`POST`, multipart field `backup_config`: restores a `.cfg` upload. 401 without a session/token, `409 "Error! Upload failed."` when the part is missing — but **any readable file answers `200` with an empty body**, valid archive or not. See "Restore upload" below.',
  'restore_reboot.php': '`GET`, also the carrier of the whole Restart/Restore UI. Its Restart buttons answer with `reboot_gateway` / `reboot_wifi` flags, which the page turns into a logout+wait or a 90 s radio delay.',
  'actionHandler/ajaxSet_product_registration.php': 'Registration nudge. `{"status":"registration_declined"}` turns it off permanently.',
  'actionHandler/ajaxSet_Reset_Restore.php': 'Every destructive button on Restart/Restore: `restart` × `wifi|wifi-router|gateway`, `restore` × `wifi|gateway|password`. No captcha, no re-auth — `restore/password` puts the admin password back to the label default.',
  'actionHandler/ajaxSet_mta_Line_Diagnostics.php': 'VoIP MTA line reset — unrelated to networking but reachable from several pages.',
  'actionHandler/ajax_userbar.php': 'NOT auth-gated: returns WAN IP, client counts and firewall level with no session.',
};

const CHROME = new Set([
  'actionHandler/ajaxSet_logout.php',
  'actionHandler/ajax_language.php',
  'actionHandler/ajax_userbar.php',
  'actionHandler/ajaxSet_SessionActive.php',
]);

// Per-page detail that cannot be derived from the crawl (inline handlers, wiring).
const PAGE_NOTES = {
  'restore_reboot.php': [
    '`POST restore_reboot_upload.php` ← `#upload-config` (`uploadFileToServer`, multipart `backup_config`)',
    'every destructive button funnels through `setResetInfo()` → `ajaxSet_Reset_Restore.php` — ' +
      '`#btn2` restart/wifi, `#btn3` restart/wifi-router, `#btn4` restore/wifi, ' +
      '`#btn5` restore/gateway, `#btn6` **restore/password (password back to the factory default)**',
  ],
};

function cell(s) {
  return String(s ?? '').replace(/\|/g, '\\|').replace(/\n/g, ' ');
}

function collapse(list, max = 4) {
  if (list.length <= max) return list.map((x) => `\`${x}\``).join(', ');
  return `${list.slice(0, max).map((x) => `\`${x}\``).join(', ')} …+${list.length - max} more`;
}

function renderMarkdown(report) {
  const pages = report.pages;
  const live = pages.filter((p) => p.kind === 'page');
  const errors = pages.filter((p) => p.kind === 'error');
  const downloadOnly = live.filter((p) => p.contentDisposition);

  const endpoints = new Map();
  for (const p of live) {
    for (const e of p.endpoints) {
      const key = `${e.method} ${e.url}`;
      if (!endpoints.has(key)) endpoints.set(key, { method: e.method, url: e.url, pages: new Set(), triggers: new Set(), via: new Set() });
      const agg = endpoints.get(key);
      agg.pages.add(p.page);
      for (const t of e.triggers) agg.triggers.add(t);
      for (const v of e.via) agg.via.add(v);
    }
  }

  const L = [];
  L.push('# SURFboard G36 — Admin UI map');
  L.push('');
  L.push(`Crawled ${report.generatedAt} against \`${report.base}\` (firmware \`AR01.05.020.13_032624_735.NCS.20\`).`);
  L.push('');
  L.push(`- **${live.length}** authenticated pages, **${endpoints.size}** distinct endpoints`);
  L.push(`- **${errors.length}** probed URLs answered with an error page (bad params / nonexistent)`);
  L.push(`- Session alive throughout the crawl: ${report.sessionAliveAtEnd ? 'yes' : 'no'}`);
  L.push('');
  L.push('Request-parameter encryption is hard-disabled in this firmware (`if (false)` in');
  L.push('`encryptParametersIfNeeded`), so every endpoint takes plain JSON.');
  L.push('');

  L.push('## Navigation tree');
  L.push('');
  L.push('The `#menu-*` markup on every page defines ten sections:');
  L.push('');
  for (const [group, items] of NAV) {
    L.push(`- **${group}**`);
    for (const item of items) L.push(`  - ${item}`);
  }
  L.push('');
  L.push('Not in the nav, but reachable: `wan_configuration.php`, the eight');
  L.push('`wireless_network_configuration_edit.php` pages, the `*_edit.php` / `*_add.php`');
  L.push('sub-pages, `wizard_step1..3.php`, `opensource.php` and `restore_reboot_download.php`.');
  L.push('');

  L.push('## Auth gate');
  L.push('');
  const gateCounts = {};
  for (const p of live) gateCounts[p.unauthStatus] = (gateCounts[p.unauthStatus] ?? 0) + 1;
  L.push('Anonymous request result for every page (second pass, no cookies):');
  L.push('');
  L.push('| Unauth status | Pages |');
  L.push('|---------------|-------|');
  for (const [k, v] of Object.entries(gateCounts)) L.push(`| ${k} | ${v} |`);
  L.push('');

  const ungated = live.filter((p) => p.unauthStatus === 200);
  const ungatedNotes = {
    'opensource.php': 'static open-source licence text (~437 KB), no settings or device data',
    'docsis_rf_spectrum_analyzer.php':
      'the page **shell** renders without auth, but its data handler ' +
      '`GET actionHandler/ajax_docsis_spectrum_analyzer.php` returns **401**, so nothing is disclosed — ' +
      'a gating inconsistency, not a leak',
  };
  if (ungated.length) {
    L.push(`Every admin page is gated except ${ungated.length}:`);
    L.push('');
    for (const p of ungated) L.push(`- \`${p.page}\` — ${ungatedNotes[p.page] ?? 'returns 200 without a session'}`);
    L.push('');
  } else {
    L.push('Every admin page is gated.');
    L.push('');
  }
  L.push('The real unauthenticated data leak is `actionHandler/ajax_userbar.php` — 200 with live WAN');
  L.push('IP, client counts and firewall level, with no session. `at_a_glance.php` is a correct auth');
  L.push('probe (401/200).');
  L.push('');

  L.push('## Endpoint inventory');
  L.push('');
  for (const method of ['GET', 'PUT', 'POST', 'DELETE']) {
    const list = [...endpoints.values()].filter((e) => e.method === method).sort((a, b) => a.url.localeCompare(b.url));
    if (!list.length) continue;
    L.push(`### ${method} (${list.length})`);
    L.push('');
    L.push('| Endpoint | Used by | Trigger |');
    L.push('|----------|---------|---------|');
    for (const e of list) {
      const trig = [...e.triggers].map((t) => `\`${t}()\``).join(', ') || '—';
      L.push(`| \`${cell(e.url)}\` | ${cell(collapse([...e.pages]))} | ${cell(trig)} |`);
    }
    L.push('');
  }
  L.push('Naming is inconsistent in this firmware: `ajaxSet_*` handlers are also used for **reads**');
  L.push('(`readServerRecord`), so the method column, not the name, is authoritative.');
  L.push('');
  L.push('Four endpoints appear on **every** page as part of the shared chrome and are omitted from');
  L.push('the per-page detail below: `PUT ajax_language.php` (language switcher),');
  L.push('`GET ajax_userbar.php` + `PUT ajaxSet_logout.php` + `POST ajaxSet_SessionActive.php`');
  L.push('(status bar, logout, session heartbeat).');
  L.push('');
  L.push('**Every write must carry `X-CSRF-Token`.** No page JS sets it: the shared chrome installs');
  L.push('`$.ajaxSetup({beforeSend: … sessionStorage.getItem("CsrfToken")})`, so it is stamped on all');
  L.push('ajax traffic including GETs. Omitting it on a write returns `401` *and* destroys the');
  L.push('session server-side; omitting it on a GET is harmless.');
  L.push('');

  L.push('## Notable endpoints');
  L.push('');
  for (const [url, note] of Object.entries(NOTES)) {
    L.push(`- \`${url}\` — ${note}`);
  }
  L.push('');

  if (downloadOnly.length) {
    L.push('### Config backup');
    L.push('');
    for (const p of downloadOnly) {
      const name = String(p.contentDisposition ?? '').replace(/backup_\d+\.cfg/, 'backup_<timestamp>.cfg');
      const size = p.contentLength ?? p.bytes;
      L.push(`\`GET /${p.page}\` → \`${p.contentType}\`, \`${name}\`, ${size} bytes.`);
    }
    L.push('');
    L.push('Format is the OpenSSL `enc` envelope: `Salted__` + 8-byte salt + AES-CBC ciphertext');
    L.push('(block-aligned), i.e. passphrase-encrypted with a key that is not exposed in the web UI.');
    L.push('Decrypting it would disclose the stored admin credential, Wi-Fi PSKs and every');
    L.push('service/mapping — worth pursuing against the firmware image. Obvious passphrase');
    L.push('candidates (serial, MAC, model, SSID, admin password, vendor names) were tried across');
    L.push('aes-128/192/256-CBC with md5 and sha256 key derivation: no match.');
    L.push('');
  }

  L.push('### Restore upload');
  L.push('');
  L.push('`POST /restore_reboot_upload.php` — multipart, field `backup_config`. The Restart/Restore');
  L.push('page\'s `#upload-config` button builds a `FormData` and calls');
  L.push('`uploadFileToServer("restore_reboot_upload.php", …)`, which maps to');
  L.push('`communicateToServer("POST", url, false, …)` — `contentType:false` is what makes it a real');
  L.push('multipart request instead of JSON.');
  L.push('');
  L.push('| request | answer |');
  L.push('|---------|--------|');
  L.push('| no session, or no `X-CSRF-Token` | `401` (and, without the token, the session dies) |');
  L.push('| `backup_config` part missing, empty, or wrongly named | `409 "Error! Upload failed."` |');
  L.push('| `backup_config` carries *any readable file* | `200`, empty body |');
  L.push('');
  L.push('So a `200` means "received", never "validated": a 17-byte text file is accepted exactly like');
  L.push('a real archive. Exercised once with the current 20,336-byte archive: the request timed out as');
  L.push('the gateway restarted, the UI was unreachable for ~5 minutes, and the configuration came back');
  L.push('unchanged. A garbage upload left the running config untouched too, but nothing confirms');
  L.push('whether it is held for the next boot, so the CLI treats the upload as unverified.');
  L.push('');
  L.push('### Wi-Fi write and captcha');
  L.push('');
  L.push("Not part of the crawl above (the router's Wi-Fi pages are outside its scope), recorded here");
  L.push('because a client needs them:');
  L.push('');
  L.push('- page: `GET /wireless_network_configuration_edit.php?id=N`, with `N` in 1,2,3,4,7,8');
  L.push('  (primary/secondary/guest × 2.4/5 GHz; 5 and 6 are dead routes)');
  L.push('- write: `PUT /actionHandler/ajaxSet_wireless_network_configuration_edit.php` with');
  L.push('  `{radio_enable, ssid:N, network_name, security, enable_wmm, broadcast_ssid, network_password?}`;');
  L.push('  omit `network_password` to keep the stored passphrase, which is never rendered');
  L.push('- answers: `200` applied (empty body), `470` captcha missing or wrong, `401` session gone');
  L.push('- captcha image: `GET /purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3&<ms>` (204×45,');
  L.push('  1-bit BMP)');
  L.push('- captcha code, audio form: `GET /purecaptcha_txt.php?pwd=<ms>` returns hex ciphertext;');
  L.push('  `speakCaptcha()` on the edit page derives `sjclPbkdf2(pwd, salt, 1000, 128)` and calls');
  L.push('  `sjclCCMdecrypt(key, hex, nonce, "ARRIS", 128)`. `salt` and `nonce` are embedded in that');
  L.push('  function and change per page load. In OpenSSL terms: PBKDF2-HMAC-SHA256, 1000 iterations,');
  L.push('  16-byte key, AES-128-CCM, 16-byte tag over the associated data `ARRIS`.');
  L.push('');
  L.push('### Session lifecycle after a change');
  L.push('');
  L.push('A Wi-Fi write restarts services a few seconds later. The admin session dies with them, but the');
  L.push('gateway keeps counting it as active: `PUT ajaxSet_login.php` answers');
  L.push('`{"session_overtake":true}` indefinitely, and the UI shows the takeover prompt to every');
  L.push('browser even though nothing holds the session. A logout sent after the restart is a no-op');
  L.push('(`200`, nothing cleared). Taking the stale session over and logging out again does clear it.');
  L.push('During the first ~30–60 s after the restart the login endpoint also accepts connections and');
  L.push('then never answers, so a client needs generous timeouts and retries there.');
  L.push('');
  L.push('### Firmware update');
  L.push('');
  L.push('There is no firmware-update page or handler in this UI. `software.php` only carries the');
  L.push('product-registration toggle; firmware is delivered by the operator.');
  L.push('');

  L.push('## Page inventory');
  L.push('');
  L.push('| Page | Title | Menu id | Gate | Fields | Endpoints |');
  L.push('|------|-------|---------|------|--------|-----------|');
  for (const p of live.slice().sort((a, b) => a.page.localeCompare(b.page))) {
    const fields = p.inputs.length + p.selects.length + p.textareas.length;
    L.push(
      `| \`${cell(p.page)}\` | ${cell(p.title)} | ${cell(p.menuId ?? '')} | ${p.unauthStatus} | ${fields} | ${p.endpoints.length} |`,
    );
  }
  L.push('');

  if (errors.length) {
    L.push('### Probed but rejected');
    L.push('');
    L.push('These answered with the firmware error screen (`URL is invalid! It should not be');
    L.push('modified manually`) or a non-page response — i.e. not real routes:');
    L.push('');
    L.push(errors.map((p) => `\`${p.page}\``).join(', '));
    L.push('');
  }

  L.push('## Per-page detail');
  L.push('');
  for (const p of live.slice().sort((a, b) => a.page.localeCompare(b.page))) {
    L.push(`### \`${p.page}\`${p.title ? ` — ${p.title}` : ''}`);
    L.push('');
    const own = p.endpoints.filter((e) => !CHROME.has(e.url));
    if (p.contentDisposition) {
      L.push(`- **binary download** — \`${p.contentDisposition}\` (see Config backup)`);
    }
    if (own.length) {
      for (const e of own) {
        const t = e.triggers.length ? ` ← ${e.triggers.map((x) => `\`${x}()\``).join(', ')}` : '';
        L.push(`- \`${e.method} ${e.url}\`${t}`);
      }
    } else if (!p.contentDisposition) {
      L.push('- no page-specific endpoints (static view)');
    }
    if (p.forms.length) L.push(`- forms: ${p.forms.map((f) => `#${f.id || '?'}[${f.method}]`).join(', ')}`);
    if (PAGE_NOTES[p.page]) for (const line of PAGE_NOTES[p.page]) L.push(`- ${line}`);
    if (p.inputs.length) {
      const shown = p.inputs.slice(0, 40).map((i) => {
        const bits = [`\`${i.id}\``];
        if (i.type !== 'text') bits.push(i.type);
        if (i.value !== null && i.value !== '' && i.value !== '[set]') bits.push(`=${String(i.value).slice(0, 24)}`);
        if (i.disabled) bits.push('(disabled)');
        return bits.join('');
      });
      L.push(`- fields: ${shown.join(', ')}${p.inputs.length > 40 ? ` …+${p.inputs.length - 40}` : ''}`);
    }
    if (p.selects.length) L.push(`- selects: ${p.selects.map((s) => `\`${s.id}\`(${s.options.length})`).join(', ')}`);
    L.push('');
  }

  return `${L.join('\n')}\n`;
}

// --render-only rebuilds the markdown from an existing JSON crawl.
if (argv.includes('--render-only')) {
  const jsonPath = path.join(OUT_DIR, 'surfboard-admin-ui-map.json');
  const report = JSON.parse(fs.readFileSync(jsonPath, 'utf8'));
  const mdPath = path.join(OUT_DIR, 'surfboard-admin-ui-map.md');
  fs.writeFileSync(mdPath, renderMarkdown(report));
  console.log(`re-rendered ${mdPath} from ${jsonPath}`);
} else {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}