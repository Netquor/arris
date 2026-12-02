<?php
/**
 * Router for PHP's built-in server.
 *
 * Serves the real static files from the extracted rootfs and sends everything
 * else to the firmware's index.php, mimicking lighttpd's fastcgi setup.
 *
 * Note: PHP's CLI server does not honor auto_prepend_file for router scripts in
 * every build, so the mock device layer is required explicitly here as well.
 */
$MOCK = __DIR__;
require_once $MOCK . '/prepend.php';

$root = __DIR__ . '/tree';
$path = parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH);
$file = $root . $path;

if ($path !== '/' && is_file($file)) {
    return false;
}
require $root . '/index.php';
