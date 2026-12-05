# Finalize the verified mesh-only hotspot

The user deferred custom DHCP/subnet and internet work and asked to finalize the
native Wi-Fi Direct path that passed phone-to-Linux-peer ping tests.

Implement the proven legacy AP as an application-owned, persistent user-session
host. Embed its C# WinRT controller and fixed PowerShell protocol in the desktop
binary. Send credentials only through stdin, compile the fixed controller in
memory, serialize requests, and tie the child to a kill-on-close Windows job.
No arbitrary test duration, external driver, registry changes or internet NAT.
Do not interfere with an independently running Windows Mobile Hotspot: tell the
user to stop it before starting the Skein-owned AP.

Use native endpoint adapter identities to locate the actual hotspot interface;
do not infer it from English descriptions or publish an unrelated uplink. Wait
for the first client to establish the group/network before enabling mesh access.
Keep explicit gateway/subnet approval and preserve remote approvals and paused
connection state on edits. Stop the AP even when daemon cleanup fails. Service
shutdown releases the owned process; closing to the tray keeps it running.

- [x] Implement controller, serialized JSON host and process supervisor.
- [x] Test protocol startup/errors/EOF/timeouts/cleanup without opening an AP.
- [x] Update service lifecycle and UI copy for the mesh-only behavior.
- [x] Run relevant backend/frontend tests and a native start/status/stop cycle.
- [x] Build an installer containing the finalized mesh-only backend, keeping
  deferred internet/DHCP/CLI experiments out of its release payload.

Do not push or change the Linux package unless separately requested. The final
installed desktop still needs its own phone-to-peer acceptance check; the prior
prototype result must not be misrepresented as testing the new installer.

Verification: backend tests and vet passed; frontend tests (129) and build passed.
Native start/status/stop cycle passed. Final installed phone-to-peer test remains pending.
Installer: dist/mesh-hotspot-20261206-013500/skein-hotspot-mesh-only-amd64-installer.exe
SHA256: be16032523798484a697c4de8aec033c99d21e71d4ca9b380129cba4f9a3153a
