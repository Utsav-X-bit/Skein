# Windows hotspot routing prototype implementation plan

> **For agentic workers:** Use the executing-plans workflow to implement these steps sequentially. No commits or live installation are requested.

**Goal:** Establish a physically verified Windows hotspot packet path before changing the production gateway implementation.

**Architecture:** Inspect ICS using Administrator Windows PowerShell 5.1. Evaluate whether its public sharing function can be disabled temporarily without stopping the access point, allowing ordinary routed mesh traffic with original client addresses. Capture before/during/after and restore the exact previous sharing pair. Only evaluate a replacement internet NAT if the access point survives and mesh routing works. Do not introduce a driver on speculation or substitute source translation for subnet authority.

**Files:** `scripts/Inspect-HotspotRouting.ps1` for bounded read-only inspection; a separate experiment launcher/worker only after its preconditions are established. Production `internal/subnet`, daemon, and installer changes depend on physical evidence.

- [x] Inspect native WinRT state, adapter addresses, routes, and elevated ICS COM mappings; save a compact report without credentials.
- [x] Validate the classic ICS approach: elevated inspection reported Mobile Hotspot On with one client but no enabled classic ICS pair. `Get-NetNat` reported Invalid class. Do not attempt to disable sharing through that API.
- [x] Build an alternative native Wi-Fi Direct legacy AP prototype (`scripts/hotspot-prototype`). Microsoft documents this access-point mode for desktop apps and ordinary Wi-Fi clients. It cannot coexist with Mobile Hotspot, so the experiment temporarily stops the latter and uses its existing credentials in memory.
- [x] Implement a bounded experiment with a durable snapshot, an independent rollback process, before/during/after packet capture, and no changes to unrelated sharing, firewall, drivers, or NAT instances. Compile using the installed framework compiler and Windows metadata without downloading a runtime or driver. Five recovery fixtures pass, including cleanup failures and adapter replacement.
- [ ] Execute while the phone continuously pings the PC's mesh address. Abort and restore immediately if the hotspot goes off.
- [ ] Verify restored hotspot state, original sharing pair, addresses, and internet configuration, and inspect the capture.
- [ ] If native routing succeeds, evaluate internet NAT coexistence with explicit source-preservation tests; otherwise select a different packet path from evidence.
- [ ] Integrate only a proven path into the daemon lifecycle and Hotspot tab, with failure/cleanup tests and physical remote-peer and TCP/UDP checks before claiming support.

Known constraints: WinDivert documents that its forward layer cannot block packets before Windows NAT. Windows Packet Filter's free-use licence does not permit general commercial redistribution; it is not being added. A successful local ping alone is insufficient to establish remote subnet routing or normal internet access.

## Current artifacts and execution

- `dist/hotspot-routing-admin.json`: completed elevated read-only inspection.
- `scripts/hotspot-prototype/Compile-LegacyAccessPoint.ps1`: compiles the C# access-point lifecycle helper; compilation passed.
- `scripts/hotspot-prototype/Test-Recovery.ps1`: runs actual recovery code with mocked networking operations, without elevation. Five fixtures passed.
- `scripts/hotspot-prototype/Invoke-LegacyAccessPointProbe.ps1`: Run launches a bounded Worker and a separate Restore process. The report and packet trace are written to an explicitly supplied new directory. The original hotspot must be On; the experiment targets this test network's `192.168.137.1` gateway and `10.144.144.1` mesh address. It does not install a new daemon or claim general support.
- An eight-second startup experiment was requested through UAC, targeting `dist/native-ap-startup-01`. Windows subsequently returned "The operation was canceled by the user." The experiment did not start or create its report directory, and it made no live network changes. An approved Administrator launch is required to obtain physical evidence. There is no live success claim yet.

Microsoft API reference and desktop sample:
https://learn.microsoft.com/en-us/windows-hardware/drivers/partnerapps/wi-fi-direct

## First physical prototype result

`dist/native-ap-test-01/report.json` records the direct AP Started, with two
client endpoint pairs, and subsequent restoration of Mobile Hotspot to On with
no recovery errors. A fresh read confirmed Mobile Hotspot On with a client.
The packet trace contains no mesh-address ICMP packets, so this run establishes
AP/client association only, not successful mesh delivery.

The supervisor falsely reported restoration failure because Windows PowerShell's
`Start-Process` returned an empty ExitCode after waiting for a successful child.
A real subprocess regression first reproduced that empty result; retaining the
child process handle fixes both exit-0 and exit-7 tests. The five mocked recovery
fixtures still pass. The helper also avoids native device disposal under the
connection callback lock. Original interface settings are now captured before
Mobile Hotspot is stopped, since stopping it changes forwarding itself.

During subsequent inspection, the Skein service was stopped and the mesh address
was absent. The probe now refuses to change networking when `10.144.144.1` is
missing. Another phone ping capture requires an active mesh; no further live
network change has been made in response to this supervisor error.

## Second physical prototype result

`dist/native-ap-test-02/report.json` records successful completion and restoration
with no errors. The user observed that `ping 10.144.144.1` worked and ordinary
internet access did not. The native AP phase ran from approximately 22:45:06 to
22:46:06 IST on 2026-12-04. Its trace includes echo requests from
`192.168.137.123` to `10.144.144.1` and echo replies in the opposite direction.
No uplink-translated mesh echo requests were found in that phase; those appear
in the Mobile Hotspot baseline instead. This establishes phone-to-gateway mesh-IP
reachability without rewriting the client source. It does not yet establish
phone-to-remote-peer forwarding.

Internet sharing is not implemented by this prototype. Read-only inspection
identified Windows 11 Home Single Language and an unavailable WinNAT CIM class.
Do not assume that enabling Hyper-V is an available solution on this edition.
Before expanding the Windows backend, determine whether simultaneous ordinary
internet access is required for the initial build, and identify a remote peer
with the explicit hotspot approval needed for the next physical test. An
additional packet-processing dependency needs separate evaluation if native
selective internet sharing cannot be demonstrated; re-enabling the original
Mobile Hotspot path would undo the successful routing change.
