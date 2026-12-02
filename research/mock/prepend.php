<?php
/**
 * Mock "device layer" for the Hitron CODA6X web UI.
 *
 * The real firmware links these globals from a native PHP extension that talks
 * to the RDKB/CCSP data model. None of that exists on a laptop, so this file
 * provides an in-memory/JSON-backed stand-in. The application code under
 * work/rootfs/www/hitron is NOT modified.
 */
error_reporting(E_ALL & ~E_DEPRECATED & ~E_NOTICE & ~E_WARNING);
ini_set('display_errors', '1');

define('MOCK_DIR', __DIR__);
define('MOCK_STATE', MOCK_DIR . '/state.json');
define('MOCK_LOG', MOCK_DIR . '/rdkb.log');

function mock_load() {
    static $s = null;
    if ($s === null) {
        $raw = @file_get_contents(MOCK_STATE);
        $s = $raw ? (json_decode($raw, true) ?: []) : [];
    }
    return $s;
}
function mock_save($s) {
    file_put_contents(MOCK_STATE, json_encode($s, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES));
}
function mock_log($m) {
    @file_put_contents(MOCK_LOG, date('c') . ' ' . $m . "\n", FILE_APPEND);
}

if (!function_exists('getStr')) {
    function getStr($key, $index = 0) {
        $s = mock_load();
        mock_log("getStr  $key [$index]");
        if (!array_key_exists($key, $s)) return "";
        $v = $s[$key];
        if (is_array($v)) return isset($v[$index]) ? $v[$index] : "";
        return $v;
    }
}

if (!function_exists('setStr')) {
    function setStr($key, $value, $bCommit = false) {
        $s = mock_load();
        $s[$key] = $value;
        mock_save($s);
        mock_log("setStr  $key = " . (is_scalar($value) ? $value : json_encode($value)) . " commit=" . ($bCommit ? 'true' : 'false'));
        return true;
    }
}

if (!function_exists('addTblObj')) {
    function addTblObj($key) {
        mock_log("addTblObj $key");
        return true;
    }
}
if (!function_exists('delTblObj')) {
    function delTblObj($key) {
        mock_log("delTblObj $key");
        return true;
    }
}

if (!function_exists('getInstanceIds')) {
    function getInstanceIds($root) {
        $s = mock_load();
        $ids = [];
        $root = rtrim($root, '.') . '.';
        foreach ($s as $k => $v) {
            if (strpos($k, $root) === 0) {
                $rest = substr($k, strlen($root));
                if (preg_match('/^(\d+)\./', $rest, $m)) $ids[$m[1]] = true;
            }
        }
        ksort($ids);
        return implode(',', array_keys($ids));
    }
}
if (!function_exists('getInstanceIDs')) {
    function getInstanceIDs($root) { return getInstanceIds($root); }
}

// Some builds expose these helpers under slightly different names.
if (!function_exists('getInstanceId')) {
    function getInstanceId($key) { return getInstanceIds($key); }
}
