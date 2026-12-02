#!/usr/bin/env node
/**
 * wizard.mjs — ARRIS SURFboard (Xfinity G36) gateway driver
 *
 * Reverse-engineered on 2026-11-28. Zero dependencies (Node 18+, tested on 26).
 * Everything is plain JSON: this firmware has parameter encryption hard-disabled
 * (`encryptParametersIfNeeded` is wrapped in `if (false)`, `addUserInfoToEncryptObj`
 * is an empty stub), so nothing needs sjcl wrapping.
 *
 * Commands
 *   info                  Unauthenticated landing page: device info + all SSIDs
 *   login [--force]       Log in; --force takes over an active session
 *   heartbeat             Is our session still alive? (401 = we got booted)
 *   audit [--force]       info + authenticated state: wifi, banner, wizard step
 *   wifi                  Per-network SSID + security (ids 1,2,3,4,7,8)
 *   banner                Is the Product Registration modal still armed?
 *   decline-registration  Permanently disable the Product Registration modal
 *   captcha               Fetch + decrypt the current captcha (proves the decode)
 *   step1 --new-password  Initial setup only: set the admin password
 *   step2 [opts]          Wizard step 2: set Wi-Fi (defaults to values on the page)
 *   step3 [opts]          Wizard step 3: time settings, then logs out
 *   reboot                Restart the gateway
 *   logout                End our session and drop the --jar file
 *
 * Global flags
 *   --json                Machine-readable output
 *   --verbose             Log every HTTP request
 *   --password <pw>       Admin password (default: $MODEM_PW, else ~/.modempw)
 *   --base <url>          Gateway base URL (default: http://192.168.0.1)
 *
 * Exit codes: 0 ok, 1 error, 2 session already active (no --force)
 */

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { pathToFileURL } from 'node:url';

// --- Captcha crypto constants (from cmn/js/sjclCrypto.js) -------------------
const CAPTCHA_SALT = Buffer.from('285c6d31bdd1a65b', 'hex');
const CAPTCHA_NONCE = Buffer.from('1036afd1df30fecd', 'hex');
const CAPTCHA_AAD = Buffer.from('ARRIS');
const CAPTCHA_ITERATIONS = 1000;
const CAPTCHA_KEY_BITS = 128;

// Wi-Fi network ids on wireless_network_configuration_edit.php
const WIFI_NETWORKS = [
  { id: 1, group: 'Primary Home', band: '2.4 GHz' },
  { id: 2, group: 'Primary Home', band: '5 GHz' },
  { id: 3, group: 'Secondary Home', band: '2.4 GHz' },
  { id: 4, group: 'Secondary Home', band: '5 GHz' },
  { id: 7, group: 'Guest', band: '2.4 GHz' },
  { id: 8, group: 'Guest', band: '5 GHz' },
];

const SECURITY_LABELS = {
  'WPA3-Personal': 'WPA3 Personal (AES)',
  'WPA3-Personal-Transition': 'WPA2/WPA3 Mixed Personal (AES)',
  'WPA2-Personal': 'WPA2-PSK (AES)',
  'WPA-WPA2-Personal': 'WPA/WPA2-PSK (TKIP/AES)',
  None: 'Open (no password)',
};

// --- Tiny cookie jar --------------------------------------------------------
class Jar {
  #cookies = new Map();

  absorb(res) {
    const list =
      typeof res.headers.getSetCookie === 'function'
        ? res.headers.getSetCookie()
        : [res.headers.get('set-cookie')].filter(Boolean);

    for (const raw of list) {
      const pair = raw.split(';', 1)[0];
      const eq = pair.indexOf('=');
      if (eq < 0) continue;
      const name = pair.slice(0, eq).trim();
      const value = pair.slice(eq + 1).trim();
      if (value === '' || /expires=Thu, 01 Jan 1970/i.test(raw)) this.#cookies.delete(name);
      else this.#cookies.set(name, value);
    }
  }

  get header() {
    return [...this.#cookies].map(([k, v]) => `${k}=${v}`).join('; ');
  }

  entries() {
    return [...this.#cookies];
  }

  load(entries) {
    this.#cookies = new Map(entries);
  }

  has(name) {
    return this.#cookies.has(name);
  }

  clear() {
    this.#cookies.clear();
  }
}

// --- Gateway client ---------------------------------------------------------
class Gateway {
  constructor({ base = 'http://192.168.0.1', timeout = 15000, verbose = false } = {}) {
    this.base = base.replace(/\/+$/, '');
    this.timeout = timeout;
    this.verbose = verbose;
    this.jar = new Jar();
    this.csrf = null;
    this.authenticated = false;
  }

  async request(method, urlPath, opts = {}) {
    const {
      body,
      json = false,
      form = null,
      redirect = 'manual',
      csrf = true,
      timeout = this.timeout,
    } = opts;
    const headers = {
      'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36',
      Accept: 'application/json, text/html;q=0.9, */*;q=0.8',
    };
    const cookie = this.jar.header;
    if (cookie) headers.Cookie = cookie;
    if (json) headers['Content-Type'] = 'application/json';
    // For FormData leave Content-Type alone so fetch adds the multipart boundary.
    if (csrf && this.csrf) headers['X-CSRF-Token'] = this.csrf;

    // A token-less WRITE is not a harmless no-op: the gateway answers 401 and
    // destroys the session server-side, so it logs out every client, including
    // the user's open UI (verified 2026-11-28 by replaying the captured
    // PHPSESSID after the rejection — it was dead). Token-less GETs are fine.
    // Refuse rather than send, because the cost of being wrong is a logout.
    const mutating = method !== 'GET' && method !== 'HEAD';
    if (mutating && csrf && !this.csrf && this.authenticated) {
      const err = new Error(
        `${method} ${urlPath} refused: no X-CSRF-Token (a token-less write kills the session)`,
      );
      err.code = 'csrf_missing';
      throw err;
    }

    const url = `${this.base}${urlPath}`;
    if (this.verbose) {
      const len = json && body !== undefined ? JSON.stringify(body).length : 0;
      console.error(`  ${method} ${urlPath}${len ? ` (${len}B json)` : ''}`);
    }

    const res = await fetch(url, {
      method,
      headers,
      body: form ? form : json ? JSON.stringify(body ?? {}) : body,
      redirect,
      signal: AbortSignal.timeout(timeout),
    });

    this.jar.absorb(res);
    const rotated = res.headers.get('x-csrf-token');
    if (rotated) this.csrf = rotated;

    const text = await res.text();
    if (this.verbose) console.error(`  -> ${res.status} ${text.length}B`);

    return { status: res.status, headers: res.headers, text, location: res.headers.get('location') };
  }

  get(urlPath, opts) {
    return this.request('GET', urlPath, opts);
  }

  put(urlPath, body, opts = {}) {
    return this.request('PUT', urlPath, { ...opts, json: true, body });
  }

  post(urlPath, body, opts = {}) {
    return this.request('POST', urlPath, { ...opts, json: true, body });
  }

  /**
   * Multipart upload. `post()` is JSON-only and would send `{}`, so any endpoint
   * fed by `uploadFileToServer()` in the UI needs this instead.
   */
  upload(urlPath, form, opts = {}) {
    return this.request('POST', urlPath, { ...opts, form });
  }

  // -- auth ------------------------------------------------------------------

  /**
   * Log in. Returns { ok, overtook } or { ok:false, reason:'session_active' }.
   *
   * Verified with an authenticated request rather than trusting the login body,
   * because a wrong password and a successful login both answer HTTP 200 here.
   *
   * The takeover call intermittently answers 401 when logins are fired in quick
   * succession (the previous session is still winding down), so each attempt is
   * verified and retried with a backoff. A session_overtake:true reply is NOT
   * proof of success: without the takeover call you are still logged out.
   */
  async login(password, { force = false, username = 'admin', attempts = 3 } = {}) {
    // One attempt, expressed as a value so a network failure can be retried too.
    const once = async () => {
      await this.get('/login.php', { redirect: 'follow' });
      const res = await this.put('/actionHandler/ajaxSet_login.php', { username, password });
      const body = parseJson(res.text);

      // The endpoint reports failures with status codes, not a JSON error body:
      //   409 = Invalid Login Credentials!, 400 = parameter validation failed.
      if (res.status === 409) return { done: true, fail: 'bad_credentials' };
      if (res.status === 400) {
        return { done: true, fail: `invalid_login_payload: ${res.text.trim().slice(0, 80)}` };
      }
      if (res.status !== 200) return { fail: `login_http_${res.status}` };

      if (body?.session_overtake) {
        if (!force) {
          return { done: true, result: { ok: false, reason: 'session_active', overtake: true } };
        }

        const takeover = await this.put('/actionHandler/ajaxSet_SessionActive.php', { session_takeover: true });
        if (await this.verify()) return { done: true, result: { ok: true, overtook: true } };

        return { fail: takeover.status === 200 ? 'auth_check_failed' : `takeover_http_${takeover.status}` };
      }

      // No takeover needed: the login response either authenticated us or not.
      if (await this.verify()) return { done: true, result: { ok: true, overtook: false } };
      return { fail: 'auth_check_failed' };
    };

    let reason = 'unknown';

    for (let attempt = 1; attempt <= attempts; attempt++) {
      this.jar.clear();
      this.csrf = null;
      this.authenticated = false;

      let out;
      try {
        out = await once();
      } catch (err) {
        // Right after a session ends the gateway sometimes blackholes the login
        // endpoint, which surfaces here as AbortSignal.timeout. It clears on its
        // own, so a timeout is retried with a longer backoff instead of failing.
        out = { fail: err.name === 'TimeoutError' ? 'timeout' : `${err.name}: ${err.message}` };
      }

      if (out.result) return { ...out.result, attempts: attempt };

      reason = out.fail;
      if (out.done) break;
      if (attempt < attempts) await sleep((reason === 'timeout' ? 5000 : 600) * attempt);
    }

    return { ok: false, reason };
  }

  /** Sets this.authenticated from a cheap authenticated request. */
  async verify() {
    const check = await this.whoami();
    this.authenticated = check.authenticated;
    return check.authenticated;
  }

  /** Persist cookies + CSRF token so a later process can reuse the session. */
  exportState() {
    return { base: this.base, cookies: this.jar.entries(), csrf: this.csrf, savedAt: new Date().toISOString() };
  }

  importState(state) {
    if (Array.isArray(state.cookies)) this.jar.load(state.cookies);
    this.csrf = state.csrf ?? null;
    this.authenticated = false;
  }

  /**
   * Auth probe. NOTE: `ajax_userbar.php` is NOT usable for this — it answers 200
   * with real status data even when logged out (it feeds the pre-login landing
   * page), so it always looks authenticated. `at_a_glance.php` is properly gated:
   * 401 when logged out, 200 when logged in.
   */
  async whoami() {
    const res = await this.get('/at_a_glance.php', { redirect: 'manual' });
    return { authenticated: res.status === 200, status: res.status };
  }

  /**
   * Session liveness. 200 = still ours, 401 = we were taken over (or expired).
   * The UI's own sendActiveNotification() uses exactly this call.
   *
   * NOTE: this endpoint rejects requests without X-CSRF-Token (401), so a 401 is
   * only meaningful once we have a token — i.e. call it after a verified login.
   * `request()` now refuses a token-less write instead of sending it, so once the
   * session is verified a 401 here means exactly one thing: someone else took it.
   */
  async heartbeat() {
    const res = await this.post('/actionHandler/ajaxSet_SessionActive.php', null, { csrf: true });
    return { active: res.status === 200, status: res.status };
  }

  // -- pre-config captcha ----------------------------------------------------

  /**
   * Decrypt the current captcha without any image/OCR.
   * The server encrypts the session's captcha string with a client-chosen
   * password (a ms timestamp), so we pick the password, ask for the blob,
   * and decrypt it ourselves.
   */
  async solveCaptcha() {
    const pwd = Date.now().toString();
    const res = await this.get(`/purecaptcha_txt.php?pwd=${encodeURIComponent(pwd)}`);
    if (res.status !== 200) {
      throw new Error(`captcha fetch failed: HTTP ${res.status}`);
    }

    const hex = res.text.trim();
    if (!/^[0-9a-f]+$/i.test(hex) || hex.length !== 40) {
      throw new Error(`unexpected captcha payload (${hex.length} chars): ${hex.slice(0, 60)}`);
    }

    const blob = Buffer.from(hex, 'hex');
    const tag = blob.subarray(blob.length - 16);
    const ct = blob.subarray(0, blob.length - 16);

    const key = crypto.pbkdf2Sync(
      pwd,
      CAPTCHA_SALT,
      CAPTCHA_ITERATIONS,
      CAPTCHA_KEY_BITS / 8,
      'sha256',
    );

    const decipher = crypto.createDecipheriv('aes-128-ccm', key, CAPTCHA_NONCE, { authTagLength: 16 });
    decipher.setAAD(CAPTCHA_AAD, { plaintextLength: ct.length });
    decipher.setAuthTag(tag);

    try {
      const plain = Buffer.concat([decipher.update(ct), decipher.final()]).toString('utf8');
      return { pwd, code: plain };
    } catch {
      // Verified 2026-11-28: this only happens once the gateway is configured.
      // The endpoint still answers (and still keys off `pwd`), but the blob no
      // longer authenticates against the documented salt/nonce — 3960 combos of
      // salt/iterations/key size/nonce/AAD/layout were tried, none matched. The
      // decode is therefore a pre-config-only capability.
      const err = new Error('captcha blob does not decrypt with the documented key');
      err.code = 'captcha_undecryptable';
      throw err;
    }
  }

  // -- reads -----------------------------------------------------------------

  /**
   * Landing page is server-rendered with device info + every SSID, pre-auth.
   *
   * This must be fetched in a CLEAN session: once authenticated, /login.php
   * redirects to the dashboard and the landing markup is gone. So swap in a
   * throwaway jar for the duration of the request and restore our session after.
   */
  async landingInfo() {
    const savedJar = this.jar;
    const savedCsrf = this.csrf;
    this.jar = new Jar();
    this.csrf = null;

    let res;
    try {
      res = await this.get('/login.php', { redirect: 'follow' });
    } finally {
      this.jar = savedJar;
      this.csrf = savedCsrf;
    }

    const html = res.text;

    const image = match1(html, /Software Image Name:<\/span>\s*<span class="value">([^<]+)</);
    const firewall = match1(html, /Firewall Security Level:<\/span>\s*<span[^>]*>([^<]+)</)
      ?? match1(html, /Firewall Security Level:[^<]*<\/span>[^<]*<span[^>]*>([^<]+)</);

    // SSIDs live in #wifi-status as <span class="value ssidValue">…</span>
    const section = sliceBetween(html, 'id="wifi-status"', '<!--') ?? html;
    const ssids = [...section.matchAll(/class="value ssidValue">([^<]+)</g)].map((m) => m[1]);

    const groups = [];
    for (const m of section.matchAll(/<span[^>]*class="readonlyLabel"><u>([^<]+)<\/u>|<span class="value ssidValue">([^<]+)</g)) {
      if (m[1]) groups.push({ group: m[1], ssids: [] });
      else if (m[2] && groups.length) groups[groups.length - 1].ssids.push(m[2]);
    }

    return { image, firewall, ssids, groups, reachable: res.status === 200 };
  }

  /** Per-network SSID + security, from the authenticated edit pages. */
  async wifi() {
    const out = [];
    for (const net of WIFI_NETWORKS) {
      const res = await this.get(`/wireless_network_configuration_edit.php?id=${net.id}`);
      if (res.status !== 200) {
        out.push({ ...net, error: `HTTP ${res.status}` });
        continue;
      }
      const html = res.text;
      const ssid = attr(html, 'network_name', 'value') ?? null;
      const security = selectedOption(sliceBetween(html, 'id="security"', '</select>'));
      out.push({
        ...net,
        ssid,
        security,
        securityLabel: SECURITY_LABELS[security] ?? security,
      });
    }
    return out;
  }

  /** Is the Product Registration modal still armed? */
  async bannerArmed() {
    const res = await this.get('/at_a_glance.php', { redirect: 'follow' });
    // The function definition always ships; only the call site matters.
    const armed = /(^|[^a-zA-Z_$])showRegistrationDialog\s*\(\s*\)\s*;/.test(res.text);
    return { armed, status: res.status };
  }

  /** Which wizard step is the gateway parked on (or done)? */
  async wizardState() {
    const res = await this.get('/', { redirect: 'manual' });
    const loc = res.location ?? '';
    if (loc.includes('wizard_step')) {
      const step = Number((loc.match(/wizard_step(\d)/) ?? [])[1] ?? 0);
      return { complete: false, step, location: loc };
    }
    return { complete: true, location: loc || '(no redirect)' };
  }

  // -- writes ----------------------------------------------------------------

  async declineRegistration() {
    const res = await this.put('/actionHandler/ajaxSet_product_registration.php', {
      status: 'registration_declined',
    });
    if (res.status !== 200) return { ok: false, status: res.status };
    const { armed } = await this.bannerArmed();
    return { ok: !armed, armed, status: res.status };
  }

  /**
   * Wizard step 1 — initial setup only (unreachable once the gateway is configured;
   * it then requires auth and refuses). Sets the admin password.
   */
  async wizardStep1(newPassword, { oldPassword = '' } = {}) {
    const page = await this.get('/wizard_step1.php', { redirect: 'follow' });
    if (page.status === 401) {
      return { ok: false, reason: 'gateway_already_configured' };
    }

    const { code } = await this.solveCaptcha();
    const res = await this.put('/actionHandler/ajaxSet_wizard_step1.php', {
      new_password: newPassword,
      old_password: oldPassword,
      __captcha: code,
    });

    return { ok: res.status === 200, status: res.status, captcha: code };
  }

  /**
   * Wizard step 2 — Wi-Fi. Reads the current form values as defaults, so you can
   * omit flags and simply re-submit what is already there.
   */
  async wizardStep2(overrides = {}) {
    const res = await this.get('/wizard_step2.php', { redirect: 'follow' });
    if (res.status !== 200) return { ok: false, reason: 'unauthenticated', status: res.status };

    const page = res.text;
    const current = {
      ssid24: attr(page, 'network_name', 'value'),
      sec24: selectedOption(sliceBetween(page, 'id="security"', '</select>')),
      pass24: attr(page, 'network_password', 'value'),
      ssid5: attr(page, 'network_name1', 'value'),
      sec5: selectedOption(sliceBetween(page, 'id="security1"', '</select>')),
      pass5: attr(page, 'network_password1', 'value'),
    };

    const next = { ...current, ...pickDefined(overrides) };
    if (next.sec24 !== 'None' && !next.pass24) throw new Error('2.4 GHz password required (or use --24sec None)');
    if (next.sec5 !== 'None' && !next.pass5) throw new Error('5 GHz password required (or use --5sec None)');

    const net24 = { security: next.sec24, network_name: next.ssid24 };
    const net5 = { security: next.sec5, network_name: next.ssid5 };
    if (next.sec24 !== 'None') net24.network_password = next.pass24;
    if (next.sec5 !== 'None') net5.network_password = next.pass5;

    const put = await this.put('/actionHandler/ajaxSet_wizard_step2.php', {
      network_setting_24g: net24,
      network_setting_5g: net5,
    });

    return { ok: put.status === 200, status: put.status, applied: { net24, net5 }, previous: current };
  }

  /** Wizard step 3 — time settings. Logs the session out afterwards. */
  async wizardStep3({ timeZone = '', timeFormat = '24', dateFormat = 'MM/DD/YYYY' } = {}) {
    const res = await this.put('/actionHandler/ajaxSet_wizard_step3.php', {
      time_zone: timeZone, // "" = automatic
      time_format: timeFormat,
      date_format: dateFormat,
    });
    this.authenticated = false;
    return { ok: res.status === 200, status: res.status };
  }

  async reboot() {
    const res = await this.put('/actionHandler/ajaxSet_Reset_Restore.php', {
      action: 'restart',
      module: 'gateway',
    });
    return { ok: res.status === 200, status: res.status };
  }

  /** End our session, so the UI does not hit the takeover prompt. */
  async logout() {
    const res = await this.put('/actionHandler/ajaxSet_logout.php', {});
    this.authenticated = false;
    this.csrf = null;
    this.jar.clear();
    return { ok: res.status === 200, status: res.status };
  }
}

// --- helpers ----------------------------------------------------------------
function parseJson(text) {
  if (!text) return null;
  const t = text.trim();
  if (!t.startsWith('{') && !t.startsWith('[')) return null;
  try {
    return JSON.parse(t);
  } catch {
    return null;
  }
}

function match1(haystack, re) {
  const m = haystack.match(re);
  return m ? m[1].trim() : null;
}

function sliceBetween(haystack, startNeedle, endNeedle) {
  const i = haystack.indexOf(startNeedle);
  if (i < 0) return null;
  const j = endNeedle ? haystack.indexOf(endNeedle, i + startNeedle.length) : -1;
  return j > 0 ? haystack.slice(i, j) : haystack.slice(i);
}

function attr(html, id, name) {
  const m = html.match(new RegExp(`id="${id}"[^>]*\\b${name}="([^"]*)"`))
    ?? html.match(new RegExp(`\\b${name}="([^"]*)"[^>]*id="${id}"`));
  return m ? m[1] : null;
}

function selectedOption(selectHtml) {
  if (!selectHtml) return null;
  const m = selectHtml.match(/<option value="([^"]+)"[^>]*\bselected\b/);
  if (m) return m[1];
  return match1(selectHtml, /<option value="([^"]+)"/);
}

function pickDefined(obj) {
  return Object.fromEntries(Object.entries(obj).filter(([, v]) => v !== undefined));
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function readPassword(flag) {
  // typeof check matters: `--password ''` must mean "empty", not "omitted".
  if (typeof flag === 'string') return flag;
  if (typeof process.env.MODEM_PW === 'string') return process.env.MODEM_PW;
  const file = path.join(os.homedir(), '.modempw');
  try {
    const pw = fs.readFileSync(file, 'utf8').replace(/\r?\n$/, '');
    if (!pw) throw new Error('empty');
    return pw;
  } catch {
    throw new Error(`no admin password: pass --password, set $MODEM_PW, or create ${file}`);
  }
}

/**
 * Login that throws a readable error instead of letting downstream calls fail
 * with a mysterious 302/401. Keeps exit code 2 ("session busy") distinct.
 */
async function requireLogin(gw, flags) {
  // Reuse a session loaded from --jar when it is still valid.
  if (gw.csrf && (await gw.verify().catch(() => false))) return { ok: true, reused: true };

  const res = await gw.login(readPassword(flags.password), { force: Boolean(flags.force) });
  if (res.ok) {
    gw.ownedSession = true; // we opened it, so releaseSession() may close it
    return res;
  }

  const messages = {
    session_active: 'another admin session is active — re-run with --force to take it over',
    bad_credentials: 'login failed: wrong admin password',
    timeout: 'login timed out — the gateway can be slow to accept a new login right after a session ends; retry in a few seconds',
  };
  const err = new Error(messages[res.reason] ?? `login failed: ${res.reason}`);
  err.exitCode = res.reason === 'session_active' ? 2 : 1;
  throw err;
}

// Session persistence: --jar writes cookies+CSRF so the next process can reuse
// the session (that is what makes `heartbeat` a real boot-detector).
let ACTIVE_GW = null;
let JAR_FILE = null;
let CURRENT_COMMAND = null;

function persistSession() {
  if (!JAR_FILE || !ACTIVE_GW?.csrf) return;
  try {
    fs.writeFileSync(JAR_FILE, `${JSON.stringify(ACTIVE_GW.exportState(), null, 2)}\n`);
  } catch (err) {
    if (ACTIVE_GW.verbose) console.error(C.dim(`  could not write ${JAR_FILE}: ${err.message}`));
  }
}

/**
 * Hand the session back when this run opened it.
 *
 * The gateway allows exactly one admin session, so a driver that logs in for a
 * read and walks away locks the user's own browser into the "another session is
 * active" prompt — the very annoyance this tool is meant to avoid. Commands that
 * are *about* the session (`login`, `heartbeat`, `logout`) are exempt, and so is
 * a run that merely reused a --jar session: that one is not ours to end.
 */
async function releaseSession() {
  const gw = ACTIVE_GW;
  if (!gw?.ownedSession || !gw.authenticated) return;
  if (['login', 'heartbeat', 'logout'].includes(CURRENT_COMMAND)) return;

  await gw.logout().catch(() => {});
  if (JAR_FILE) {
    try {
      fs.unlinkSync(JAR_FILE); // a closed session leaves nothing worth resuming
    } catch {
      /* nothing to remove */
    }
  }
}

// --- CLI --------------------------------------------------------------------
const USAGE = `ARRIS SURFboard gateway driver

Usage: node wizard.mjs <command> [options]

Commands
  info                     Unauthenticated landing page: device info + SSIDs
  login [--force]          Log in (--force takes over an active session)
  heartbeat                Check whether our session is still alive
  audit [--force]          info + authenticated state + banner status
  wifi                     Per-network SSID + security
  banner                   Is the Product Registration modal still armed?
  decline-registration     Permanently disable the Product Registration modal
  captcha                  Fetch + decrypt the current captcha
  step1 --new-password P   Set the admin password (initial setup only)
  step2 [opts]             Wizard step 2 (Wi-Fi)
      --24ssid S  --24pass P  --24sec S
      --5ssid S   --5pass P   --5sec S
  step3 [opts]             Wizard step 3 (time)
      --tz ZONE | --tz "" --time 12|24 --date MM/DD/YYYY|DD/MM/YYYY|YYYY/MM/DD
  reboot                   Restart the gateway
  logout                   End our session (drops the --jar file)

Global
  --json                   Machine-readable output
  --verbose                Log every HTTP request
  --password P             Admin password (default: $MODEM_PW or ~/.modempw)
  --base URL               Default http://192.168.0.1
  --jar FILE               Persist/reuse the session cookies + CSRF token.
                           Needed for 'heartbeat' to detect a takeover across runs.

Any command that logs in for its own work logs out again before exiting, so the
gateway is never left holding a session the browser cannot enter. 'login' and
'heartbeat' are exempt (and a reused --jar session is left alone).

Exit codes: 0 ok, 1 error, 2 another session is active (re-run with --force).
`;

function parseArgs(argv) {
  const args = { _: [], flags: {} };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (!a.startsWith('--')) {
      args._.push(a);
      continue;
    }
    let key = a.slice(2);
    let value = true;
    const eq = key.indexOf('=');
    if (eq > 0) {
      value = key.slice(eq + 1);
      key = key.slice(0, eq);
    } else if (i + 1 < argv.length && !argv[i + 1].startsWith('--')) {
      value = argv[++i];
    }
    args.flags[key] = value;
  }
  return args;
}

const C = {
  dim: (s) => `\x1b[2m${s}\x1b[0m`,
  bold: (s) => `\x1b[1m${s}\x1b[0m`,
  green: (s) => `\x1b[32m${s}\x1b[0m`,
  red: (s) => `\x1b[31m${s}\x1b[0m`,
  yellow: (s) => `\x1b[33m${s}\x1b[0m`,
};

function printInfo(info) {
  console.log(C.bold('Gateway'));
  console.log(`  software image   ${info.image ?? C.dim('unknown')}`);
  console.log(`  firewall level   ${info.firewall ?? C.dim('unknown')}`);
  console.log(`\n${C.bold('Wi-Fi networks')}`);
  for (const g of info.groups) {
    console.log(`  ${g.group}`);
    for (const s of g.ssids) console.log(`    ${s}`);
  }
}

async function main() {
  const argv = process.argv.slice(2);
  if (argv.length === 0 || argv.includes('--help') || argv.includes('-h')) {
    console.log(USAGE);
    return 0;
  }

  const { _, flags } = parseArgs(argv);
  const command = _[0];
  CURRENT_COMMAND = command;
  const json = Boolean(flags.json);
  const verbose = Boolean(flags.verbose);
  const force = Boolean(flags.force);

  const gw = new Gateway({ base: flags.base ?? 'http://192.168.0.1', verbose });
  ACTIVE_GW = gw;
  JAR_FILE = typeof flags.jar === 'string' ? flags.jar : null;
  if (JAR_FILE && fs.existsSync(JAR_FILE)) {
    try {
      gw.importState(JSON.parse(fs.readFileSync(JAR_FILE, 'utf8')));
    } catch {
      /* corrupt jar: start fresh */
    }
  }
  const out = (obj) => {
    if (json) console.log(JSON.stringify(obj, null, 2));
  };

  switch (command) {
    case 'info': {
      const info = await gw.landingInfo();
      out(info);
      if (!json) {
        printInfo(info);
        if (!info.reachable) console.log(C.red('  (gateway did not answer 200)'));
      }
      return info.reachable ? 0 : 1;
    }

    case 'captcha': {
      // The captcha is session-bound, so seed the page that mints it first.
      await gw.get('/wizard_step1.php', { redirect: 'follow' }).catch(() => {});
      try {
        const { code, pwd } = await gw.solveCaptcha();
        out({ captcha: code, pwd, decoded: true });
        if (!json) console.log(`captcha: ${C.bold(code)} ${C.dim(`(pwd ${pwd})`)}`);
        return 0;
      } catch (err) {
        if (err.code !== 'captcha_undecryptable') throw err;
        out({ decoded: false, reason: 'gateway_configured' });
        if (!json) {
          console.log(C.yellow('captcha decode unavailable in this state'));
          console.log(C.dim('  The image-free decode was proven on the pre-config wizard (it decrypted the live'));
          console.log(C.dim('  captcha to "3T4P"). Once the gateway is configured, purecaptcha_txt.php still'));
          console.log(C.dim('  answers but the blob no longer authenticates against the documented key'));
          console.log(C.dim('  (3960 salt/iter/nonce/AAD/layout combinations tested).'));
          console.log(C.dim('  Use the image instead: /purecaptcha_img.php?t=login_form&scale_x=6&scale_y=3'));
        }
        return 1;
      }
    }

    case 'login': {
      const password = readPassword(flags.password);
      const res = await gw.login(password, { force });
      out(res);
      if (!json) {
        if (res.ok) console.log(`${C.green('logged in')}${res.overtook ? C.yellow(' (took over an active session)') : ''}`);
        else if (res.reason === 'session_active') {
          console.log(C.yellow('another admin session is active — re-run with --force to take it over'));
        } else if (res.reason === 'bad_credentials') {
          console.log(C.red('login failed: wrong admin password'));
        } else if (res.reason === 'timeout') {
          console.log(C.red('login timed out — the gateway can be slow to accept a login right after a session ends; retry in a few seconds'));
        } else console.log(C.red(`login failed: ${res.reason}`));
      }
      if (res.ok && !JAR_FILE && !json) {
        // Deliberate: `login` hands the session to the user. But without --jar no
        // later process can end it, and the UI will keep hitting the takeover prompt.
        console.log(C.dim('  session left open; add --jar FILE so `logout` can end it later'));
      }
      if (res.reason === 'session_active') return 2;
      return res.ok ? 0 : 1;
    }

    case 'heartbeat': {
      // With a persisted session (--jar) this reports the truth: do NOT log in,
      // or a takeover would mask the fact that we were booted.
      const reused = Boolean(JAR_FILE && gw.csrf);
      if (!reused) await requireLogin(gw, flags);
      const res = await gw.heartbeat();
      out({ ...res, reusedSession: reused });
      if (!json) {
        const suffix = reused ? '' : C.dim(' (no saved session — logged in first)');
        console.log(
          res.active ? `${C.green('session alive (200)')}${suffix}` : `${C.red(`session gone (HTTP ${res.status}) — someone took over or it expired`)}${suffix}`,
        );
      }
      return res.active ? 0 : 1;
    }

    case 'wifi': {
      await requireLogin(gw, flags);
      const nets = await gw.wifi();
      out(nets);
      if (!json) {
        for (const n of nets) {
          const label = `${n.group} ${n.band}`.padEnd(22);
          if (n.error) console.log(`  ${label} ${C.red(n.error)}`);
          else console.log(`  ${label} ${n.ssid?.padEnd(20) ?? '?'} ${C.dim(n.securityLabel ?? '')}`);
        }
      }
      return 0;
    }

    case 'banner': {
      await requireLogin(gw, flags);
      const res = await gw.bannerArmed();
      out(res);
      if (!json) {
        console.log(res.armed ? C.yellow('Product Registration modal is ARMED (will show on at_a_glance.php)') : C.green('Product Registration modal is disabled'));
      }
      return 0;
    }

    case 'decline-registration': {
      await requireLogin(gw, flags);
      const before = await gw.bannerArmed();
      if (!before.armed) {
        out({ ok: true, alreadyDisabled: true });
        if (!json) console.log(C.green('already disabled — nothing to do'));
        return 0;
      }
      const res = await gw.declineRegistration();
      out(res);
      if (!json) {
        console.log(res.ok ? C.green('declined — modal will not render again') : C.red(`failed (HTTP ${res.status}), modal still armed`));
      }
      return res.ok ? 0 : 1;
    }

    case 'step1': {
      const newPassword = flags['new-password'];
      if (!newPassword) throw new Error('step1 requires --new-password');
      const res = await gw.wizardStep1(newPassword, { oldPassword: flags['old-password'] ?? '' });
      out(res);
      if (!json) {
        if (res.ok) console.log(C.green('admin password set') + C.dim(` (captcha ${res.captcha})`));
        else if (res.reason === 'gateway_already_configured') console.log(C.yellow('gateway is already configured — step 1 is not available'));
        else console.log(C.red(`failed (HTTP ${res.status}, captcha ${res.captcha})`));
      }
      return res.ok ? 0 : 1;
    }

    case 'step2': {
      await requireLogin(gw, flags);
      const overrides = {
        ssid24: flags['24ssid'],
        pass24: flags['24pass'],
        sec24: flags['24sec'],
        ssid5: flags['5ssid'],
        pass5: flags['5pass'],
        sec5: flags['5sec'],
      };
      const res = await gw.wizardStep2(overrides);
      out(res);
      if (!json) {
        if (res.ok) {
          console.log(C.green('Wi-Fi saved'));
          console.log(`  2.4 GHz  ${res.applied.net24.network_name}  ${C.dim(res.applied.net24.security)}`);
          console.log(`  5 GHz    ${res.applied.net5.network_name}  ${C.dim(res.applied.net5.security)}`);
        } else console.log(C.red(`failed: ${res.reason ?? res.status}`));
      }
      return res.ok ? 0 : 1;
    }

    case 'step3': {
      await requireLogin(gw, flags);
      const res = await gw.wizardStep3({
        timeZone: flags.tz ?? '',
        timeFormat: flags.time ?? '24',
        dateFormat: flags.date ?? 'MM/DD/YYYY',
      });
      out(res);
      if (!json) console.log(res.ok ? C.green('time settings saved — wizard complete, session logged out') : C.red(`failed (HTTP ${res.status})`));
      return res.ok ? 0 : 1;
    }

    case 'reboot': {
      await requireLogin(gw, flags);
      const res = await gw.reboot();
      out(res);
      if (!json) console.log(res.ok ? C.yellow('gateway is restarting — allow ~2 minutes') : C.red(`failed (HTTP ${res.status})`));
      return res.ok ? 0 : 1;
    }

    case 'logout': {
      if (!(JAR_FILE && gw.csrf) && !(await gw.verify().catch(() => false))) {
        out({ ok: true, alreadyLoggedOut: true });
        if (!json) console.log(C.dim('not logged in'));
        return 0;
      }
      const res = await gw.logout();
      out(res);
      if (!json) console.log(res.ok ? C.green('logged out') : C.red(`failed (HTTP ${res.status})`));
      if (JAR_FILE) {
        try {
          fs.unlinkSync(JAR_FILE);
        } catch {
          /* nothing to remove */
        }
      }
      return res.ok ? 0 : 1;
    }

    case 'audit': {
      const info = await gw.landingInfo();
      await requireLogin(gw, flags);
      const health = await gw.heartbeat();
      const [nets, banner, state] = await Promise.all([gw.wifi(), gw.bannerArmed(), gw.wizardState()]);
      const report = {
        gateway: info,
        session: health,
        wizard: state,
        registrationBanner: banner,
        wifi: nets,
      };
      out(report);
      if (!json) {
        printInfo(info);
        console.log(`\n${C.bold('Session')}`);
        console.log(`  heartbeat        ${health.active ? C.green('alive') : C.red(`gone (${health.status})`)}`);
        console.log(`  wizard           ${state.complete ? C.green('complete') : C.yellow(`step ${state.step} pending`)}`);
        console.log(`  registration     ${banner.armed ? C.yellow('armed') : C.green('disabled')}`);
        console.log(`\n${C.bold('Wi-Fi (authenticated)')}`);
        for (const n of nets) {
          const label = `${n.group} ${n.band}`.padEnd(22);
          if (n.error) console.log(`  ${label} ${C.red(n.error)}`);
          else console.log(`  ${label} ${String(n.ssid).padEnd(20)} ${C.dim(n.securityLabel ?? '')}`);
        }
      }
      return 0;
    }

    default:
      console.error(C.red(`unknown command: ${command}`));
      console.error(USAGE);
      return 1;
  }
}

// Only run the CLI when executed directly; importing this module (e.g. from
// crawl.mjs) must not start a command.
const invokedDirectly = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;

if (invokedDirectly) {
  main()
    .then(async (code) => {
      await releaseSession();
      persistSession();
      process.exit(code);
    })
    .catch(async (err) => {
      await releaseSession();
      persistSession();
      console.error(C.red(`error: ${err.message}`));
      if (process.env.DEBUG) console.error(err);
      process.exit(err.exitCode ?? 1);
    });
}

export { Gateway, Jar, readPassword, SECURITY_LABELS, WIFI_NETWORKS };
