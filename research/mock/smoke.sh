#!/bin/bash
# Smoke-test the mock UI: log in as mso, then GET every interesting route.
# Prints "path  <bytes>  <first line>" and flags HTTP 500 / PHP errors.
B=${B:-http://127.0.0.1:8080}
CJ=$(mktemp)
H='Host: localhost'

code=$(curl -s -m 10 -c "$CJ" -H "$H" -X POST \
  --data-urlencode 'model={"username":"mso","password":"mockpassword"}' \
  "$B/1/Device/Users/Login")
case "$code" in
  *success*) ;;
  *) echo "LOGIN FAILED: $code"; exit 1 ;;
esac

paths=(
  "/1/Device/Menu/Main"
  "/1/Device/Users/Type"
  "/1/Device/Users/Manage"
  "/1/Device/Users/LoginConfig"
  "/1/Device/CM/Version"
  "/1/Device/CM/DocsisProvision"
  "/1/Device/CM/SysInfo"
  "/1/Device/CM/UsInfo"
  "/1/Device/CM/DsInfo"
  "/1/Device/CM/DsOfdm"
  "/1/Device/CM/UsOfdm"
  "/1/Device/CM/Log"
  "/1/Device/WiFi"
  "/1/Device/WiFi/BandSteering"
  "/1/Device/WiFi/GuestSSID"
  "/1/Device/WiFi/WPS"
  "/1/Device/WiFi/Hotspot"
  "/1/Device/WiFi/Radios"
  "/1/Device/WiFi/Radios/1"
  "/1/Device/WiFi/Radios/2"
  "/1/Device/WiFi/Radios/Advanced"
  "/1/Device/WiFi/SSIDs"
  "/1/Device/WiFi/SSIDs/1"
  "/1/Device/WiFi/SSIDs/2"
  "/1/Device/WiFi/Client"
  "/1/Device/Hosts"
  "/1/Device/DHCP"
  "/1/Device/DHCP/Lan"
  "/1/Device/DHCP/1"
  "/1/Device/DHCP/Reservation"
  "/1/Device/Router/SysInfo"
  "/1/Device/Router/PortForward"
  "/1/Device/Router/PortForward/Status"
  "/1/Device/Router/PortTrigger"
  "/1/Device/Firewall/Status"
  "/1/Device/Firewall/Level"
  "/1/Device/Firewall/Levels"
  "/1/Device/Firewall/Logs"
  "/1/Device/Firewall/Inbound"
  "/1/Device/Firewall/Inbound/Rules"
  "/1/Device/Firewall/ServiceFilter"
  "/1/Device/Firewall/ServiceFilter/Rules"
  "/1/Device/Firewall/DeviceFilter"
  "/1/Device/Firewall/DeviceFilter/Rules"
  "/1/Device/Firewall/KeywordFilter"
  "/1/Device/Firewall/KwdFilter"
  "/1/Device/Firewall/TimeFilter"
  "/1/Device/Advanced/AdvancedSwitch"
  "/1/Device/AdminRemoteManagement/Status"
  "/1/Device/AdminRemoteManagement/AcList"
  "/1/Device/AdminRemoteManagement/RList"
  "/1/Device/Spectrum/FreqList"
  "/1/Device/Spectrum/FreqPower"
  "/1/Device/Spectrum/Constellation"
  "/1/Device/Spectrum/RTData"
  "/1/Device/Diagnostics/Input"
  "/1/Device/Time"
  "/1/Device/USB/DeviceList"
  "/1/Device/BBU"
  "/1/Device/MoCA"
  "/1/Device/GRE"
  "/1/Device/IpPass"
  "/1/Device/IpMappingInfo/Status"
  "/1/Device/RipInfo"
  "/1/Device/StaticRouteInfo"
  "/1/Device/DDNS/Status"
  "/1/Device/DNS"
  "/1/Device/WAN"
  "/1/Device/MTA/StatusInfo"
  "/1/Device/MTA/StatusInfo/DhcpInfo"
  "/1/Device/Ether/VLAN"
  "/1/Device/Health/Settings"
  "/1/Device/TempAccess/Status"
  "/1/Device/TempAccess/Assign"
  "/1/Device/Manage"
  "/1/Device/Manage/Info"
  "/1/Device/Addons/AssiaAgent"
  "/deviceinfo"
  "/rfmetrics"
  "/pnm/rxmer"
)

fail=0
for p in "${paths[@]}"; do
  out=$(curl -s -m 15 -b "$CJ" -H "$H" "$B$p?callback=cb")
  n=${#out}
  if printf '%s' "$out" | grep -q "Internal Server Error\|Fatal error\|Uncaught"; then
    msg=$(printf '%s' "$out" | tr '<' '\n' | grep -m1 -oE "(Internal Server Error|Fatal error[^\\n]*|[A-Za-z]+Error:[^\\n]*)" | head -1)
    printf '%-52s %6s  FAIL %s\n' "$p" "$n" "$msg"
    fail=$((fail+1))
  else
    printf '%-52s %6s  %s\n' "$p" "$n" "$(printf '%s' "$out" | head -c 90 | tr -d '\n')"
  fi
done

echo
echo "failures: $fail / ${#paths[@]}"
rm -f "$CJ"
exit $((fail > 0))
