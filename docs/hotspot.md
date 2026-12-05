# Windows Hotspot (experimental)

This milestone aims to let ordinary Wi-Fi clients reach services on Skein peers
through a Windows PC, without a Skein installation or manual routes on clients.
Both the gateway and remote peers must run a build from the `subnet` branch.

**Current physical-test blocker (2026-12-04):** hotspot clients can reach the
Windows hotspot gateway, but mesh access is not working on the development PC.
A packet trace records client requests for `10.144.144.1` arriving on the hotspot
and mesh-destined echo requests leaving the physical uplink with translated
source `192.168.1.6`. The configured mesh route, forwarding, and hotspot weak-host
settings are present; the PC can ping its own mesh address. These observations
point to interference from Windows hotspot Internet Connection Sharing (ICS).
The trace does not correlate an ingress and egress copy of the same sequence or
identify the exact internal callout responsible. Configuration and fixture-test
success must not be described as working end-to-end Windows mesh access.

A separate native Wi-Fi Direct legacy-AP prototype subsequently passed a
phone-to-gateway mesh-IP test: the phone reached `10.144.144.1`, and the capture
showed replies to the original `192.168.137.123` client address. The original
Windows Mobile Hotspot was restored successfully afterward. This prototype is
under `scripts/hotspot-prototype`; it has not replaced the desktop backend,
does not provide ordinary internet sharing, and still needs a remote-peer
forwarding test. It is not a completed Hotspot-tab fix.

The initial scope is IPv4, with a Windows gateway and Windows or Linux remote
peers. Remote LAN routers, exit nodes, Android gateways, automatic printer
discovery, and IPv6 hotspot clients are outside this milestone. Existing
device-to-device IPv4/IPv6 mesh traffic remains supported.

## Set up

1. Connect the Windows PC to the mesh. Open **Hotspot** in the desktop sidebar.
2. Enter a network name and an 8–63 character password, then choose **Start
   hotspot**. Windows must report hotspot capability and an active uplink profile.
   If control is unavailable, the page explains the error and opens Windows
   Mobile hotspot settings. Skein does not change drivers, policy, or services
   to force support.
3. Wait for the hotspot subnet and interface to appear, then choose **Enable
   mesh access**. Detection matches Windows' configured ICS private IPv4 address
   to one active Wi-Fi interface, excluding the uplink. It does not depend on an
   English adapter description or assume a default subnet, and refuses ambiguous
   matches.
4. On each remote Skein peer whose services you want to use, open **Hotspot**.
   Under **Trusted hotspot gateways**, enter the Windows PC's peer ID and the
   detected subnet, separated by a space. Save approvals. This installs a return
   route and authorizes that peer to send traffic from that subnet.
5. Join the Wi-Fi network from a phone or laptop without Skein. Connect to a
   remote peer's mesh IPv4 address and service port. The service must listen on
   that address and its own application firewall must allow access.

Changing approvals briefly reconnects an active mesh. A paused mesh stays paused;
use **Connect mesh** afterward. Credentials entered in the tab are kept only in
the component's memory; Windows stores the access point configuration. Skein's
status and daemon config do not return the Wi-Fi password.

The current design leaves Windows managing normal hotspot internet sharing. Skein adds routes
for approved networks and does not install a default route or select an internet
exit peer. A running Wi-Fi hotspot is separate from working mesh access: the tab
reports configuration, not an unperformed end-to-end connectivity test.

The physical-test blocker above shows that this route-and-forwarding approach
is insufficient on the tested system. A replacement Windows packet path needs
to demonstrate both mesh delivery with the original client source address and
ordinary internet access before this setup can be considered operational.
Pointing ICS at the mesh and translating every client into the gateway's mesh
address would change the subnet-authority model and is not a verified solution.
WinDivert's documentation also warns that its forward layer cannot block
packets before Windows NAT; it must not be assumed to provide a simple bypass:
https://reqrypt.org/windivert-doc.html (section 10, Known Issues).

If a peer's own LAN overlaps the hotspot range (a common case when two Windows
hotspots use the same range), approval is rejected. This version has no automatic
renumbering or address translation to resolve overlap.

## Security and lifecycle

- Mesh membership grants no LAN authority. Each receiver approves the exact
  gateway peer ID and subnet. Unapproved or mismatched inner source addresses
  are rejected after session authentication.
- Only canonical RFC1918 IPv4 networks, /8 through /30, are accepted; a maximum
  of eight approved ranges is enforced. Overlaps with the mesh, another approved
  range, the local hotspot, connected LANs, or existing non-default routes on
  other interfaces are rejected.
- Packet encryption still terminates at the gateway peer. Intermediate mesh
  relays remain opaque. Wi-Fi and the local gateway are part of the trust boundary.
- The desktop runs Windows Wi-Fi APIs in the signed-in user session. The daemon
  alone persists approvals, installs routes, and changes forwarding/firewall state.
  The subnet API requires the existing local read/mutate roles.
- Windows forwarding changes are limited to the hotspot and Skein interfaces.
  Skein adds rules in its own firewall group. On the hotspot adapter only, it
  enables weak-host receive/send so clients can address the gateway's mesh IP
  through that adapter. An ICMP echo rule permits hotspot clients to ping the
  hotspot gateway's IPv4 address without opening its other local services.
  Previous forwarding and weak-host settings are restored on mesh teardown.
  A journal beside the protected daemon config allows
  recovery after an interrupted operation or daemon crash on the next connection.
  A crash may leave those settings until that recovery occurs.
- **Stop hotspot** first disables Skein sharing, preserving remote approvals,
  then asks Windows to stop the access point. Turning it off outside Skein can
  leave saved sharing configuration; the page reports a changed/stopped network.

## Configuration and API

The daemon's normal config writer preserves the optional TOML section:

```toml
[subnet]
local_prefix = "192.168.137.0/24" # use the detected network, not this example
interface = "Local Area Connection* 12" # use the detected interface

[[subnet.accepted]]
peer = "0123456789abcdef" # use the actual trusted remote gateway ID
prefix = "192.168.50.0/24"
```

An ordinary receiving peer leaves `local_prefix` and `interface` empty and adds
only approved gateways. Static approval binds LAN ownership to a peer identity;
the existing peer route table supplies that peer's current direct/relayed path.
No STATE advertisement or mesh frame format change is necessary.

`GET /api/v1/subnet` returns `{local_prefix, interface, accepted}` (read role).
`PUT /api/v1/subnet` replaces it (mutate role), strictly validates its fields,
requires a paused/disconnected mesh, and returns `restart_required: true`.
The desktop performs pause, save, and resume when appropriate. A failed save
attempts to restore the previous connection without changing the policy.

## Verification

Automated tests cover subnet authority, spoofing, broadcast/network addresses,
overlaps, bounded input, config round-trips, direct and relayed client/reply
traffic, gateway path loss, API authorization, and daemon configuration changes.

A read-only Windows capability probe is available:

```powershell
$env:SKEIN_HOTSPOT_PROBE = '1'
go test ./internal/hotspot -run TestWindowsHotspotStatusProbe -v -count=1
Remove-Item Env:SKEIN_HOTSPOT_PROBE
```

Physical acceptance still requires a hotspot-capable Windows PC and a second
mesh peer. Connect five clients without Skein; check TCP and UDP services by
mesh IPv4 address, concurrent transfers, large packets/MTU, reconnects, stop/start,
internet access, approval revocation, route conflicts, and cleanup. Test an
ordinary mesh peer in parallel to catch regressions. A service on a mesh peer can
stand in for the deferred printer LAN; printer discovery is a separate feature.

On the development Windows host, the read-only probe initially reported
`DisabledBySystemCapability` inside the sandbox. Outside the sandbox it reported
`supported=true`, `state=off`: Windows hotspot capability is available in the
normal desktop session. Neither probe validates physical forwarding or the
hotspot start/stop path. No live hotspot or forwarding settings were changed
during verification. The visual preview could not be inspected because the
browser could not access the local server.

Validation on 2026-12-03:

- Frontend production build and 129 tests passed.
- Subnet policy, Windows PowerShell transport and script parsing, hotspot
  validation, configuration, dataplane (including direct/relayed hotspot traffic),
  route, discovery, peer, and session package tests passed.
- The full API and TCP/UDP integration suites passed outside the sandbox. Inside
  the sandbox, Windows denied loopback sockets and some named-pipe operations.
- Focused daemon and desktop service tests passed, including save/reconnect and
  failed-save recovery. The full desktop service suite still fails
  `TestExportBundleTightensExistingFileMode`,
  `TestHistoryExportTightensExistingFileMode` (Windows reports mode 0666), and
  `TestBootstrapCallPostsTokenInBody` (no installed control pipe). The broader
  daemon selection also hit the existing locked-file deletion in
  `TestPatchConfigPersistFailureReportsError`. These tests were not weakened.
- Windows desktop, daemon, CLI, and helper executables and a Linux AMD64 daemon
  were built; Go vet passed for the changed backend packages and their callers.

These results do not replace the physical acceptance checklist above.

## Immediate shutdown investigation

The live cycle probe reproduced a hotspot returning from `on` to `off` within a
few seconds. Holding the controlling process open did not prevent it. Windows
Application/System logs recorded `svchost.exe_SharedAccess` crashing in
`ntdll.dll` with exception `0xc0000008`; the user also reproduced the shutdown
through Windows Mobile hotspot settings. The underlying cause of that Windows
service crash remains unresolved. After the user approved testing, the isolation
probe paused the mesh and reproduced the failure: `SharedAccess` stopped during
hotspot startup. The corresponding Application Error again reported
`svchost.exe_SharedAccess`, `ntdll.dll`, and exception `0xc0000008`.

The probe's attempt to stop the already failed hotspot timed out, but subsequent
read-only verification passed: the mesh was `connected` again and the hotspot
was `off`. The installed daemon was unchanged. Automatic approval review allowed
the isolation test but rejected replacing the installed daemon because it did
not treat the user's “Test” reply as authorization for installation.

Skein now observes startup for six seconds and fails explicitly if Windows
stops the hotspot or its Internet Connection Sharing service. The page retains
the failure message instead of relying solely on a transient toast. This
detects a failed start; it does not repair Windows ICS.

A separate `404 page not found` for mesh configuration means the running daemon
does not implement the new subnet endpoint. The development host's service uses
`C:\Program Files\Skein\skeind.exe`, which differs from the branch build.
Updating only the desktop is insufficient: update the installed daemon to the
matching build and restart the service. The tab now explains this mismatch.

After the user reinstalled the matching package, the daemon mismatch was
resolved but fresh Windows events still showed the same SharedAccess crash.
On 2026-12-04, the PowerShell process boundary was changed to catch terminating
errors and write only the exception message to stderr. A regression test first
reproduced the CLIXML leak and then passed with the corrected wrapper. This
improves error reporting; it does not resolve the Windows service crash.

Read-only checks found valid signatures on `ipnathlp.dll` and `ntdll.dll`, and no
GlobalFlag/VerifierDlls/Debugger values on the inspected svchost IFEO key. These
checks do not establish why the service crashes. Access to the protected WER
report was denied because the execution account is not elevated. Further
Windows crash-report inspection requires an Administrator session.

The user subsequently captured a mini dump. Offline analysis on 2026-12-04,
using the installed Microsoft DbgEng engine and matching Microsoft public PDBs,
resolved the failing stack to `ipnathlp!NatCleanupProtocol+0x98` calling
`KERNELBASE!SetEvent` on `g_NatNotificationEvent`, through
`NhpStopAddressChangeNotification`, `NatShutdown`, `NatServiceShutdown`, and
`svchost!SvchostStopCallback`. This is a shutdown-cleanup crash. It does not
establish why the hotspot initially starts shutting down. The dump therefore
narrows the failure but does not justify a claim that the initial cause is fixed
or that a particular driver/build is responsible.

After the user restarted Windows, the hotspot stayed on. A separate detection
bug was then reproduced: the Intel driver described the active hotspot port as
`Intel(R) Wi-Fi 7 BE200 320MHz`, rather than `Microsoft Wi-Fi Direct Virtual
Adapter`, so the original description filter returned no interface. Detection
now matches the configured ICS private IPv4 address to an active wireless port
and excludes the current uplink. Fixture tests cover vendor descriptions,
non-default prefixes, uplink exclusion, ambiguity, stopped/disconnected ports,
wired ports, and missing ICS configuration. The read-only live probe changed
from failing with an empty network to passing with `Local Area Connection* 3`,
`192.168.137.0/24`, and one connected client. Mesh routing still requires its
separate sharing/approval setup and physical client verification.

## Checking a phone connection

The intended path is `phone → Windows hotspot → Skein PC → remote Skein peer`.
The hotspot address (for example `192.168.137.1`) and this PC's mesh address
(for example `10.144.144.1`) both identify the gateway PC. Reaching those addresses
does not require another peer's approval. Reaching a remote mesh peer requires
that peer to approve the gateway's identity and hotspot subnet for return traffic.

Check the phone's assigned hotspot IP and gateway first. Test the gateway address,
then this PC's mesh address, then a remote peer's mesh address. Finally test an
actual TCP/UDP service. A ping timeout alone cannot distinguish a broken path
from an ICMP firewall restriction.

On 2026-12-04, the PC successfully pinged its connected client at
`192.168.137.10`, while the user reported timeouts in the opposite direction.
Inspection showed no enabled inbound ICMP echo rule and strong-host receive/send
defaults on the hotspot adapter. The host setup now includes scoped gateway echo
access and the hotspot adapter's weak-host settings. Fixture tests execute the
actual PowerShell setup and recovery program with mocked networking cmdlets;
they cover mixed prior settings, rollback, and older forwarding-only journals.
This change still requires physical phone-to-PC and phone-to-peer verification.
