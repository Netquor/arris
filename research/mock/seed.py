#!/usr/bin/env python3
"""
Seed the offline CODA6X mock with a coherent, realistic device state.

The real web app reads a CCSP/RDKB data model through getStr()/setStr(). The
mock (prepend.php) serves those calls from mock/state.json. This script builds
that file from scratch, so the whole demo is reproducible:

    ./mock/seed.py && ./mock/run.sh

Values are modelled on a Midco-style DOCSIS 3.1/4.0 plant (32x8 SC-QAM plus
OFDM/OFDMA), the factory account layout recovered from the firmware, and the
key names the controllers actually read.

Nothing here touches the firmware tree.
"""

import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "state.json")

state = {}


def put(k, v):
    state[k] = v


def table(prefix, rows):
    """rows = list of dicts -> prefix.N.key entries, plus one count key."""
    for i, row in enumerate(rows, start=1):
        for k, v in row.items():
            put(f"{prefix}{i}.{k}", v)


# --------------------------------------------------------------------------
# Identity
# --------------------------------------------------------------------------
MAC_CM = "C0:3F:0E:5A:1B:2C"
MAC_24 = "C0:3F:0E:5A:1B:2D"
MAC_50 = "C0:3F:0E:5A:1B:2E"
SERIAL = "C6X5A1B2C3D4E"

put("Device.DeviceInfo.Manufacturer", "Hitron Technologies")
put("Device.DeviceInfo.ManufacturerOUI", "C03F0E")
put("Device.DeviceInfo.ModelName", "CODA6X")
put("Device.DeviceInfo.Description", "Hitron CODA6X DOCSIS 3.1/4.0 Cable Gateway")
put("Device.DeviceInfo.ProductClass", "Home Gateway")
put("Device.DeviceInfo.SerialNumber", SERIAL)
put("Device.DeviceInfo.HardwareVersion", "1.1")
put("Device.DeviceInfo.SoftwareVersion", "8.5.0.0.4b1")
put("Device.DeviceInfo.ProvisioningCode", "")
put("Device.DeviceInfo.UpTime", "586431")
put("Device.DeviceInfo.X_HITRON_COM_WIFI.SSIDNumber", "8")
put("Device.DeviceInfo.X_HITRON_COM_WIFI.GuestNetworkNumber", "2")
put("Device.DeviceInfo.X_HITRON_COM_WEB.AccessControl.cusadminLocal", "true")
put("Device.DeviceInfo.X_HITRON_COM_WEB.AccessControl.cusadminRemote", "false")
put("Device.DeviceInfo.X_HITRON_COM_WEB.AccessControl.msoLocal", "true")
put("Device.DeviceInfo.X_HITRON_COM_WEB.AccessControl.msoRemote", "true")
put("Device.DeviceInfo.X_HITRON_COM_WEB.WebRedirect.Enable", "false")
put("Device.DeviceInfo.X_HITRON_COM_WEB.WebRedirect.URL", "")
put("Device.DeviceInfo.X_HITRON_COM_BBU.PowerType", "")
put("Device.DeviceInfo.X_HITRON_COM_USB.DiskName", "")

put("System.HardwareVersion", "1.1")
put("System.AdditionalSoftwareVersion", "8.5.0.0.4b1")
put("System.SerialNumber", SERIAL)
put("System.UpTime", "586431")
put("System.CurrentLocalTime", "Thu Nov 26 04:40:00 2026")

# --------------------------------------------------------------------------
# Accounts (factory layout: mso uid 0, cusadmin uid 2)
#
# The image carries a vendor hash for mso; it is replaced here with a SHA-512
# crypt of "mockpassword" so this tree holds no vendor credential.
# --------------------------------------------------------------------------
put("Device.Users.UserNumberOfEntries", "2")
put("Device.Users.User.1.Username", "mso")
put(
    "Device.Users.User.1.X_CISCO_COM_Password",
    "$6$FlYFRfWvoJ$OBymWjKmzJBVfjti1czAsGQgkj8hmrJYnlu0L3WfLpEQmBwK09zipLIGqNx5faSICU49vM9LtRKniUlwTreRv1",
)
put("Device.Users.User.2.Username", "cusadmin")
put("Device.Users.User.2.Enable", "true")
# '!' is what accountman writes for "customer has not set a password yet"
put("Device.Users.User.2.X_HITRON_COM_AppPassword", "!")
put("Login.IdleTime", "3600")
put("Login.AppIdleTime", "3600")
put(
    "Login.UserInfo",
    "passwd=$6$FlYFRfWvoJ$OBymWjKmzJBVfjti1czAsGQgkj8hmrJYnlu0L3WfLpEQmBwK09zipLIGqNx5faSICU49vM9LtRKniUlwTreRv1",
)

put("Device.X_HITRON_COM_App.Enable", "true")
put("Device.X_HITRON_COM_App.DeploymentName", "Midco")
put("Device.X_HITRON_COM_App.VendorList", "midco,hitron")
put("Device.X_HITRON_COM_App.DefFwLevel", "3")
put("Device.X_HITRON_COM_App.KeepLogin", "false")
put("Device.X_HITRON_COM_App.RssiThreshold", "-70")
put("Device.X_HITRON_COM_App.Users.UserNumberOfEntries", "1")
put("Device.X_HITRON_COM_App.Users.User.1.Name", "mso")
put("Device.X_HITRON_COM_App.Users.User.1.UserID", "1")
put("Device.X_HITRON_COM_App.Users.User.1.Count", "0")

# --------------------------------------------------------------------------
# DOCSIS: 32 SC-QAM downstream, 2 OFDM, 4 SC-QAM upstream, 1 OFDMA
# --------------------------------------------------------------------------
DS_START = 555_000_000
ds_rows = []
for i in range(32):
    ds_rows.append(
        f"lockStatus=Locked&frequency={DS_START + i * 6_000_000}"
        f"&modulation=QAM256&signalStrength={3.4 + (i % 5) * 0.3:.1f}"
        f"&snr={41.2 + (i % 4) * 0.3:.1f}&channelId={i + 1}"
        f"&dsoctets={18_446_744_073_000_000 + i * 913_117}"
        f"&correcteds={120 + i * 7}&uncorrect={0}"
    )
put("Docsis.DownstreamChannel_Overview", ds_rows)

put(
    "Docsis.DownstreamOFDMChannel_Overview",
    [
        "receive=OPERATE&ffttype=4K&Subcarr0freqFreq=750000000&plclock=1&ncplock=1"
        "&mdc1lock=1&plcpower=1.8&SNR=42.1&dsoctets=9_223_372_036_854_000_000"
        "&correcteds=0&uncorrect=0",
        "receive=OPERATE&ffttype=4K&Subcarr0freqFreq=846000000&plclock=1&ncplock=1"
        "&mdc1lock=1&plcpower=1.4&SNR=41.4&dsoctets=4_611_686_018_427_000_000"
        "&correcteds=0&uncorrect=0",
    ],
)

us_freqs = [17_600_000, 24_000_000, 30_400_000, 36_800_000]
us_rows = []
for i, f in enumerate(us_freqs):
    us_rows.append(
        f"status=operate&portId={i + 1}&frequency={f}&modtype=ATDMA"
        f"&signalStrength={44.5 + i * 0.5:.1f}&bandwidth=6400000&channelId={i + 1}"
        f"&scdmaMode=ATDMA"
    )
put("Docsis.UpstreamChannel_Overview", us_rows)

put(
    "Docsis.UpstreamOFDMAChannel_Overview",
    [
        "uschindex=5&state=OPERATE&frequency=45000000&digAtten=0&digAttenBo=0"
        "&channelBw=40&repPower=45.5&repPower1_6=44.8&fftVal=2K"
    ],
)

put("Docsis.MacAddress", MAC_CM)
put("Docsis.IPAddress", "73.15.42.18")
put("Docsis.IPv6Address", "2600:1700:1a2b:3c4d::5a1b")
put("Docsis.SubnetMask", "255.255.252.0")
put("Docsis.Gateway", "73.15.40.1")
put("Docsis.LeaseTimeRemaining", "241823")
put("Docsis.NetworkAccess", "Allowed")
put("Docsis.DOCSISConfigFileName", "midco_coda6x_1g.cfg")
put("Docsis.ProvStatus_HwInit", "Completed")
put("Docsis.ProvStatus_FindDownstream", "Completed")
put("Docsis.ProvStatus_Ranging", "Completed")
put("Docsis.ProvStatus_DHCP", "Completed")
put("Docsis.ProvStatus_TimeOfDay", "Completed")
put("Docsis.ProvStatus_DownloadCMConfigFile", "Completed")
put("Docsis.ProvStatus_Registration", "Completed")
put("Docsis.ProvStatus_EAEStatus", "Authorized")
put("Docsis.ProvStatus_BPIStatus", "Enabled")

put(
    "Docsis.CmEventLog",
    "index[]=1&time[]=Thu Nov 26 03:12:44 2026&type[]=Information&priority[]=5"
    "&event[]=CM-STATUS message sent. Event Type Code: 16; Chan ID: 1; DSID: N/A; MAC Addr: N/A"
    "&index[]=2&time[]=Thu Nov 26 03:12:41 2026&type[]=Information&priority[]=5"
    "&event[]=Received Response to Broadcast Maintenance Request"
    "&index[]=3&time[]=Thu Nov 26 03:12:02 2026&type[]=Information&priority[]=5"
    "&event[]=SYNC Timing Synchronization failure - no candidates in candidate list"
    "&index[]=4&time[]=Thu Nov 26 03:11:58 2026&type[]=Warning&priority[]=3"
    "&event[]=MDD message timeout",
)

# --------------------------------------------------------------------------
# WAN / LAN / router
# --------------------------------------------------------------------------
put("Device.X_CISCO_COM_DeviceControl.DeviceMode", "Router")
put("Device.X_CISCO_COM_DeviceControl.ErouterEnable", "true")
put("Device.X_CISCO_COM_DeviceControl.DisableGuiElements", "")
put("Device.X_CISCO_COM_DeviceControl.WanAddressMode", "DHCP")
put("Device.X_CISCO_COM_DeviceControl.WanStaticIPAddress", "")
put("Device.X_CISCO_COM_DeviceControl.WanStaticSubnetMask", "")
put("Device.X_CISCO_COM_DeviceControl.WanStaticGatewayIP", "")
put("Device.X_CISCO_COM_DeviceControl.LanManagementEntry.1.LanIPAddress", "192.168.0.1")
put("Device.X_CISCO_COM_DeviceControl.LanManagementEntry.1.LanSubnetMask", "255.255.255.0")
put("Device.X_CISCO_COM_DeviceControl.NameServer1", "68.105.28.11")
put("Device.X_CISCO_COM_DeviceControl.NameServer2", "68.105.29.11")
put("Device.X_CISCO_COM_DeviceControl.SambaUsbEnable", "false")
put("Device.X_CISCO_COM_CableModem.IPAddress", "192.168.100.1")
put("Device.X_CISCO_COM_CableModem.SubnetMask", "255.255.255.0")
put("Device.X_CISCO_COM_CableModem.CMStatus", "Operational")

put("Device.X_HITRON_COM_PublicLan.IPAddress", "")
put("Device.X_HITRON_COM_PublicLan.SubnetMask", "")
put("Device.X_HITRON_COM_LanAsWan.Enable", "false")
put("Device.X_HITRON_COM_RemoteAccess.Enable", "false")
put("Device.X_HITRON_COM_RemoteAccess.IpRangeNumberOfEntries", "0")

put("Device.DHCPv4.Client.1.DHCPStatus", "Bound")
put("Device.DHCPv4.Client.1.IPAddress", "73.15.42.18")
put("Device.DHCPv4.Client.1.SubnetMask", "255.255.252.0")
put("Device.DHCPv4.Client.1.IPRouters", "73.15.40.1")

put("Device.DHCPv4.Server.PoolNumberOfEntries", "1")
put("Device.DHCPv4.Server.Pool.1.IPRouters", "192.168.0.1")
put("Device.DHCPv4.Server.Pool.1.SubnetMask", "255.255.255.0")
put("Device.DHCPv4.Server.Pool.1.DNSServers", "68.105.28.11,68.105.29.11")
put("Device.DHCPv4.Server.Pool.1.DNSServersEnabled", "true")
put("Device.DHCPv4.Server.Pool.1.DomainName", "home")
put("Device.DHCPv4.Server.Pool.1.X_HITRON_COM_DNSProxyEnabled", "false")
put("Device.DHCPv4.Server.Pool.1.X_HITRON_COM_DNSProxyHostName", "")
put("Device.DHCPv4.Server.Pool.1.StaticAddressNumberOfEntries", "2")
put("Device.DHCPv6.Server.Pool.1.X_RDKCENTRAL-COM_DNSServers", "2606:4700:4700::1111")
put("Device.DHCPv6.Server.Pool.1.X_RDKCENTRAL-COM_DNSServersEnabled", "true")

put("Device.IP.Interface.1.IPv4Address.1.IPAddress", "192.168.0.1")
put("Device.IP.Interface.1.IPv4Address.1.SubnetMask", "255.255.255.0")
put("Device.IP.Interface.1.IPv4Address.1.AddressingType", "Static")

# DHCP leases
leases = [
    ("Apple-MacBook-Pro", "3C:22:FB:9A:11:01", "192.168.0.24", "1"),
    ("iPhone-15", "8C:85:90:4B:22:02", "192.168.0.31", "1"),
    ("Roku-Ultra", "B0:A7:37:11:33:03", "192.168.0.42", "1"),
    ("Nest-Thermostat", "18:B4:30:55:44:04", "192.168.0.51", "1"),
    ("HP-OfficeJet", "9C:93:4E:77:55:05", "192.168.0.62", "1"),
    ("PlayStation-5", "A8:80:55:99:66:06", "192.168.0.71", "1"),
    ("work-laptop", "F0:18:98:AA:77:07", "192.168.0.83", "1"),
    ("iPad-Air", "DC:A9:04:CC:88:08", "192.168.0.94", "1"),
]
put("Device.Hosts.HostNumberOfEntries", str(len(leases)))
for i, (name, mac, ip, active) in enumerate(leases, start=1):
    put(f"Device.Hosts.Host.{i}.HostName", name)
    put(f"Device.Hosts.Host.{i}.PhysAddress", mac)
    put(f"Device.Hosts.Host.{i}.Active", "true" if active == "1" else "false")
    put(f"Device.Hosts.Host.{i}.IPv4AddressNumberOfEntries", "1")
    put(f"Device.Hosts.Host.{i}.IPv6AddressNumberOfEntries", "0")
    put(f"Device.Hosts.Host.{i}.IPv4Address.1.IPAddress", ip)
    put(f"Device.Hosts.Host.{i}.IPv4Address.1.X_HITRON_COM_AddressSource", "DHCP")
    put(f"Device.Hosts.Host.{i}.X_HITRON_COM_ConnectType", "WiFi" if i in (2, 4, 8) else "Ethernet")
    put(f"Device.Hosts.Host.{i}.Layer1Interface", "Device.WiFi.SSID.2." if i in (2, 4, 8) else "Device.Ethernet.Interface.1.")

# DHCP pool clients (used for hostname fallback in the WiFi client list)
put("Device.DHCPv4.Server.Pool.1.ClientNumberOfEntries", str(len(leases)))
for i, (name, mac, ip, _active) in enumerate(leases, start=1):
    put(f"Device.DHCPv4.Server.Pool.1.Client.{i}.MACAddress", mac)
    put(f"Device.DHCPv4.Server.Pool.1.Client.{i}.IPAddress", ip)
    put(f"Device.DHCPv4.Server.Pool.1.Client.{i}.X_CISCO_COM_HostName", name)

# DHCP reservations
reservations = [
    ("HP-OfficeJet", "9C:93:4E:77:55:05", "192.168.0.62"),
    ("PlayStation-5", "A8:80:55:99:66:06", "192.168.0.71"),
]
for i, (name, mac, ip) in enumerate(reservations, start=1):
    put(f"Device.DHCPv4.Server.Pool.1.StaticAddress.{i}.X_CISCO_COM_HostName", name)
    put(f"Device.DHCPv4.Server.Pool.1.StaticAddress.{i}.Chaddr", mac)
    put(f"Device.DHCPv4.Server.Pool.1.StaticAddress.{i}.Yiaddr", ip)

# --------------------------------------------------------------------------
# WiFi: 2 radios, 8 SSIDs (4 per band, guests = 7/8)
# --------------------------------------------------------------------------
put("Device.WiFi.RadioNumberOfEntries", "2")
radios = [
    {
        "Enable": "true",
        "OperatingStandards": "g,n",
        "OperatingChannelBandwidth": "20MHz",
        "Channel": "6",
        "AutoChannelEnable": "true",
        "ExtensionChannel": "Auto",
        "X_CISCO_COM_ObssCoex": "1",
        "X_COMCAST_COM_IGMPSnoopingEnable": "true",
        "X_HITRON_COM_SecondaryChannel": "",
    },
    {
        "Enable": "true",
        "OperatingStandards": "a,n,ac,ax",
        "OperatingChannelBandwidth": "80MHz",
        "Channel": "44",
        "AutoChannelEnable": "false",
        "ExtensionChannel": "AboveControlChannel",
        "X_CISCO_COM_ObssCoex": "0",
        "X_COMCAST_COM_IGMPSnoopingEnable": "true",
        "X_COMCAST_COM_DFSEnable": "false",
        "X_HITRON_COM_SecondaryChannel": "",
    },
]
table("Device.WiFi.Radio.", radios)

ssids = [
    ("Midco-5A1B2C", "ath0", MAC_24, "1"),
    ("Midco-5A1B2C-5G", "ath1", MAC_50, "2"),
    ("Midco-5A1B2C-2.4-2", "ath2", "C0:3F:0E:5A:1B:2F", "1"),
    ("Midco-5A1B2C-5G-2", "ath3", "C0:3F:0E:5A:1B:30", "2"),
    ("Midco-5A1B2C-2.4-3", "ath4", "C0:3F:0E:5A:1B:31", "1"),
    ("Midco-5A1B2C-5G-3", "ath5", "C0:3F:0E:5A:1B:32", "2"),
    ("Midco-5A1B2C-Guest", "ath6", "C0:3F:0E:5A:1B:33", "1"),
    ("Midco-5A1B2C-Guest-5G", "ath7", "C0:3F:0E:5A:1B:34", "2"),
]
keys = [
    "hK4vN2mQ8xT1",
    "pR7wZ3nB6yL9",
    "aD2fG5hJ8kM1",
    "sC4vB7nM2qW9",
    "zX6cV1bN4mK7",
    "qW3eR6tY9uI2",
    "gU5eS7tY2uJ4",
    "tR8eW2qA5sD7",
]
for i, ((ssid, ifname, bssid, radio), psk) in enumerate(zip(ssids, keys), start=1):
    put(f"Device.WiFi.SSID.{i}.SSID", ssid)
    put(f"Device.WiFi.SSID.{i}.Name", ifname)
    put(f"Device.WiFi.SSID.{i}.BSSID", bssid)
    put(f"Device.WiFi.SSID.{i}.Enable", "true")
    put(f"Device.WiFi.SSID.{i}.LowerLayers", f"Device.WiFi.Radio.{radio}.")
    put(f"Device.WiFi.SSID.{i}.X_COMCAST-COM_DefaultSSID", ssid)
    put(f"Device.WiFi.AccessPoint.{i}.SSIDAdvertisementEnabled", "true")
    put(f"Device.WiFi.AccessPoint.{i}.WMMEnable", "true")
    put(f"Device.WiFi.AccessPoint.{i}.WPS.Enable", "false")
    put(f"Device.WiFi.AccessPoint.{i}.Security.ModeEnabled", "WPA2-Personal")
    put(f"Device.WiFi.AccessPoint.{i}.Security.X_CISCO_COM_EncryptionMethod", "AES")
    put(f"Device.WiFi.AccessPoint.{i}.Security.X_COMCAST-COM_KeyPassphrase", psk)
    put(f"Device.WiFi.AccessPoint.{i}.Security.KeyPassphrase", psk)
    put(f"Device.WiFi.AccessPoint.{i}.X_CISCO_COM_MACFilter.Enable", "false")
    put(f"Device.WiFi.AccessPoint.{i}.X_CISCO_COM_MACFilter.FilterAsBlackList", "false")
    put(f"Device.WiFi.AccessPoint.{i}.X_CISCO_COM_MacFilterTableNumberOfEntries", "0")
    put(f"Device.WiFi.AccessPoint.{i}.AssociatedDeviceNumberOfEntries", "0")

# Two wireless clients on the 5G primary, one on 2.4G
wifi_clients = [(2, [("8C:85:90:4B:22:02", "-48"), ("18:B4:30:55:44:04", "-61")]), (1, [("DC:A9:04:CC:88:08", "-55")])]
for ap, clients in wifi_clients:
    put(f"Device.WiFi.AccessPoint.{ap}.AssociatedDeviceNumberOfEntries", str(len(clients)))
    for j, (mac, rssi) in enumerate(clients, start=1):
        put(f"Device.WiFi.AccessPoint.{ap}.AssociatedDevice.{j}.MACAddress", mac)
        put(f"Device.WiFi.AccessPoint.{ap}.AssociatedDevice.{j}.X_COMCAST-COM_RSSI", rssi)
        put(f"Device.WiFi.AccessPoint.{ap}.AssociatedDevice.{j}.AuthenticationState", "Authenticated")

put("Device.WiFi.X_RDKCENTRAL-COM_BandSteering.Enable", "false")
put("Device.WiFi.X_RDKCENTRAL-COM_ATM.Enable", "false")
put("Device.WiFi.X_RDKCENTRAL-COM_ATM.Policy", "false")
put("Device.WiFi.X_HITRON_COM_Mobile.80211R", "false")
put("Device.WiFi.NeighboringWiFiDiagnostic.DiagnosticsState", "None")

# --------------------------------------------------------------------------
# Port forwarding / triggers
# --------------------------------------------------------------------------
forwards = [
    ("Plex Media Server", "32400", "32400", "32400", "32400", "TCP", "192.168.0.24", "true"),
    ("Minecraft", "25565", "25565", "25565", "25565", "TCP", "192.168.0.83", "true"),
    ("Xbox Live", "3074", "3074", "3074", "3074", "UDP", "192.168.0.71", "false"),
]
put("Device.NAT.PortMappingNumberOfEntries", str(len(forwards)))
put("Device.NAT.X_Comcast_com_EnablePortMapping", "true")
put("Device.NAT.X_CISCO_COM_PortTriggers.Enable", "false")
put("Device.NAT.X_CISCO_COM_PortTriggers.TriggerNumberOfEntries", "0")
for i, (name, pub, pubend, pri, priend, proto, ip, en) in enumerate(forwards, start=1):
    put(f"Device.NAT.PortMapping.{i}.Description", name)
    put(f"Device.NAT.PortMapping.{i}.ExternalPort", pub)
    put(f"Device.NAT.PortMapping.{i}.ExternalPortEndRange", pubend)
    put(f"Device.NAT.PortMapping.{i}.InternalPort", pri)
    put(f"Device.NAT.PortMapping.{i}.InternalPortEndRange", priend)
    put(f"Device.NAT.PortMapping.{i}.Protocol", proto)
    put(f"Device.NAT.PortMapping.{i}.InternalClient", ip)
    put(f"Device.NAT.PortMapping.{i}.RemoteIpBegin", "0.0.0.0")
    put(f"Device.NAT.PortMapping.{i}.RemoteIpEnd", "0.0.0.0")
    put(f"Device.NAT.PortMapping.{i}.Enable", en)

# --------------------------------------------------------------------------
# Firewall
# --------------------------------------------------------------------------
put("Device.X_CISCO_COM_Security.Firewall.IPSecPassthrough", "true")
put("Device.X_CISCO_COM_Security.Firewall.L2TPPassthrough", "true")
put("Device.X_CISCO_COM_Security.Firewall.PPTPPassthrough", "true")
put("Device.X_CISCO_COM_Security.InternetAccess.LogEntryNumberOfEntries", "0")
put("Device.X_CISCO_COM_Security.X_HITRON_COM_IPv6Inbond.Enable", "false")
put("Device.X_HITRON_COM_IPv6Inbond.WanPingEnable", "false")
put("Device.X_HITRON_COM_IPv6Inbond.RuleNumberOfEntries", "0")
put("Device.X_HITRON_COM_App.Firewall.LevelNumberOfEntries", "3")
for i, (name, desc) in enumerate(
    [("High", "Block all inbound, log dropped packets"), ("Medium", "Block inbound except common services"), ("Low", "Permit most inbound traffic")],
    start=1,
):
    put(f"Device.X_HITRON_COM_App.Firewall.Level.{i}.Name", name)
    put(f"Device.X_HITRON_COM_App.Firewall.Level.{i}.Description", desc)
for n in ("KwdFilterNumberOfEntries", "SrvFilterNumberOfEntries", "TimeFilterNumberOfEntries"):
    put(f"Device.X_HITRON_COM_App.Firewall.{n}", "0")

# --------------------------------------------------------------------------
# Routing, DDNS, MoCA, USB, BBU, LTE, MTA, time
# --------------------------------------------------------------------------
put("Device.Routing.Router.1.IPv4ForwardingNumberOfEntries", "0")
put("Device.Routing.RIP.X_CISCO_COM_DefaultMetric", "2")
put("Device.Routing.RIP.X_CISCO_COM_UpdateInterval", "30")
put("Device.Routing.RIP.InterfaceSetting.1.Interface", "lan")
put("Device.Routing.RIP.InterfaceSetting.1.SendRA", "false")
put("Device.Routing.RIP.InterfaceSetting.1.AcceptRA", "false")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_AuthenticationType", "None")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_ReceiveVersion", "RIPv2")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_SendVersion", "RIPv2")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_SimplePassword", "")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_Md5KeyID", "1")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_Md5KeyValue", "")
put("Device.Routing.RIP.InterfaceSetting.1.X_CISCO_COM_Neighbor", "")

put("Device.X_CISCO_COM_DDNS.Enable", "false")
put("Device.X_CISCO_COM_DDNS.Service.1.Enable", "false")
put("Device.X_CISCO_COM_DDNS.Service.1.ServiceName", "dyndns")
put("Device.X_CISCO_COM_DDNS.Service.1.Domain", "myhome.dyndns.org")
put("Device.X_CISCO_COM_DDNS.Service.1.Username", "")
put("Device.X_CISCO_COM_DDNS.Service.1.Password", "")
put("Device.X_CISCO_COM_DDNS.Service.1.UpdateInterval", "0")
put("Device.X_CISCO_COM_DDNS.Service.1.ConnectionState", "Disconnected")

put("Device.MoCA.Interface.1.Enable", "false")
put("Device.MoCA.Interface.1.Status", "Down")
put("Device.MoCA.Interface.1.MACAddress", "C0:3F:0E:5A:1B:2C")
put("Device.MoCA.Interface.1.FirmwareVersion", "2.0.0")
put("Device.MoCA.Interface.1.CurrentOperFreq", "0")
put("Device.MoCA.Interface.1.PrivacyEnabledSetting", "false")
put("Device.MoCA.Interface.1.KeyPassphrase", "")
put("Device.MoCA.Interface.1.PreferredNC", "false")
put("Device.MoCA.Interface.1.BeaconPowerLimit", "0")
put("Device.MoCA.Interface.1.TxPowerLimit", "0")
put("Device.MoCA.Interface.1.X_CISCO_COM_ChannelScanning", "false")
put("Device.MoCA.Interface.1.X_HITRON_COM_ChannelPlan", "D")
put("Device.MoCA.Interface.1.Stats.BytesSent", "0")
put("Device.MoCA.Interface.1.Stats.BytesReceived", "0")

put("Device.UPnP.Device.UPnPIGD", "true")
put("Device.Time.Enable", "true")
put("Device.Time.NTPServer1", "time.midco.net")
put("Device.Time.LocalTimeZone", "US/Central")
put("Device.Time.DaylightSaving", "true")
put("Device.Time.DaylightSavingOffset", "3600")
put("Device.Time.TimeOffset", "-21600")

put("Interface.Eth_LinkStatus", "Up")
put("Interface.Eth_CurBitRate", "1000")
put("Interface.Eth_MaxBitRate", "1000")
put("Interface.Eth_DuplexMode", "Full")
put("Interface.Eth_Neg", "Auto")
put("Interface.Eth_Power", "On")
put("Device.Ethernet.Interface.1.Status", "Up")
put("Device.Ethernet.Interface.1.MaxBitRate", "1000")

# MTA (voice) — enabled but unprovisioned, which is the common Midco state
put("MTA.Enable", "true")
put("MTA.RegistrationStatus", "Registered")
put("MTA.LineTableNumberOfEntries", "2")
put("MTA.MACAddress", "C0:3F:0E:5A:1B:2C")
put("MTA.IPAddress", "73.15.42.19")
put("MTA.SubnetMask", "255.255.252.0")
put("MTA.Gateway", "73.15.40.1")
put("MTA.PrimaryDHCPServer", "73.15.40.1")
put("MTA.PrimaryDNS", "68.105.28.11")
put("MTA.SecondaryDNS", "68.105.29.11")
put("MTA.FQDN", "mta-5a1b2c.midco.net")
put("MTA.DHCPOption3", "73.15.40.1")
put("MTA.DHCPOption6", "68.105.28.11,68.105.29.11")
put("MTA.DHCPOption8", "")
put("MTA.LeaseTimeRemaining", "241800")
put("MTA.TftpStatus", "Success")
put("MTA.Security", "BPI+")
put("MTA.VoiceProtocol", "SIP")
put("MTA.QualityMetric", "Good")
put("MTA.LineStatus", "Operational")
put("MTA.LineStatus1", "Operational")
put("MTA.LineStatus2", "Operational")
put("MTA.VoiceCallLog", "")

# --------------------------------------------------------------------------
# LTE backup / BBU / USB (present, disabled)
# --------------------------------------------------------------------------
put("Device.X_HITRON_COM_LteBackup.Enable", "false")
put("Device.X_HITRON_COM_LteBackup.Mode", "Auto")
put("Device.X_HITRON_COM_LteBackup.LTE_Connection", "Disconnected")
put("Device.X_HITRON_COM_LteBackup.LTE_ISP", "")
put("Device.X_HITRON_COM_LteBackup.LTE_SignalStrength", "0")
put("Device.X_HITRON_COM_LteBackup.LTE_WANIP", "")
put("Device.X_HITRON_COM_LteBackup.LTE_IMSI", "")
put("Device.X_HITRON_COM_LteBackup.LTE_APN", "")
put("Device.X_HITRON_COM_LteBackup.LTE_APN_Auto", "true")
put("Device.X_HITRON_COM_LteBackup.LTE_APN_Authentication", "None")
put("Device.X_HITRON_COM_LteBackup.LTE_APN_ProfileName", "")
put("Device.X_HITRON_COM_LteBackup.LTE_APN_Username", "")
put("Device.X_HITRON_COM_LteBackup.LTE_APN_Password", "")
put("Device.X_HITRON_COM_LteBackup.Dongle_Vendor", "")
put("Device.X_HITRON_COM_LteBackup.Dongle_HardwareVersion", "")
put("Device.X_HITRON_COM_LteBackup.Dongle_SoftwareVersion", "")
put("Device.X_HITRON_COM_LteBackup.Dongle_IMEI", "")
put("Device.X_HITRON_COM_LteBackup.Dongle_RX_Monthly", "0")
put("Device.X_HITRON_COM_LteBackup.Dongle_TX_Monthly", "0")

# --------------------------------------------------------------------------
# TelemetryAssist (hidden /<info> endpoints)
# --------------------------------------------------------------------------
put("TelemetryAssist.MSO", "Midco")
put("TelemetryAssist.HwModel", "CODA6X")
put("TelemetryAssist.HwManufacturer", "Hitron")
put("TelemetryAssist.SwVerion", "8.5.0.0.4b1")
put("TelemetryAssist.CMTS_MAC", "00:1A:C1:44:55:66")
put("TelemetryAssist.ConnectType", "DOCSIS")
put("TelemetryAssist.Status", "Operational")
put("TelemetryAssist.TimeStamp", "2026-11-26T04:40:00Z")
put("TelemetryAssist.DsChannel", "32")
put("TelemetryAssist.UsChannel", "4")
put("TelemetryAssist.OFDMChannel", "2")
put("TelemetryAssist.OFDMAChannel", "1")

# --------------------------------------------------------------------------
# Management / diagnostics defaults
# --------------------------------------------------------------------------
put("Device.ManagementServer.EnableCWMP", "false")
put("Device.ManagementServer.URL", "")
put("Device.ManagementServer.Username", "")
put("Device.ManagementServer.Password", "")
put("Device.IP.Diagnostics.IPPing.DiagnosticsState", "None")
put("Device.IP.Diagnostics.TraceRoute.DiagnosticsState", "None")
put("Device.IP.Diagnostics.TraceRoute.RouteHopsNumberOfEntries", "0")
put("Device.DNS.Client.Server.1.DNSServer", "68.105.28.11")
put("Device.DNS.Client.Server.2.DNSServer", "68.105.29.11")

# --------------------------------------------------------------------------
# Write
# --------------------------------------------------------------------------
with open(OUT, "w") as f:
    json.dump(state, f, indent=1, sort_keys=True)
    f.write("\n")

print(f"wrote {OUT}: {len(state)} keys")
