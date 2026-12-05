# Installing the subnet receiver on CachyOS

Use the prebuilt Linux receiver archive made from the current local `subnet`
working copy. Do not install the old public Git HEAD for this test: it lacks the
subnet approvals and return-route handling. This installs an updated desktop,
daemon, CLI and helper; the Linux PC does not need to run a hotspot.

1. Send your friend the complete `skein-linux-subnet-<timestamp>.tar.gz` archive.
2. Extract it with the file manager and quit Skein, including its tray icon.
3. Open a terminal inside the extracted directory and run `bash install.sh` as
   the normal desktop user. The installer asks for sudo for system changes.
4. Open Skein from the application menu. The system installation's existing
   config, identity and access grants under `/etc/skein` are preserved.
5. If not already joined, use the normal join flow with a current invitation
   from the Windows gateway. Its identity must be a known remote mesh peer.
6. Open **Hotspot → Trusted hotspot gateways**, enter the trusted gateway's ID
   and hotspot subnet, and choose **Save approvals and reconnect**. For this
   test setup the line is:

   ```text
   f908b10861dc24fd 192.168.137.0/24
   ```

7. Send the Linux PC's mesh IPv4 address from **Overview** back to the Windows
   user. Use that address for the phone-to-remote-peer test. The Linux service's
   own firewall must allow the tested application or ICMP.

The wrapper automatically selects AMD64 or ARM64, checks the bundled SHA-256
manifest, and uses the existing Arch-family installer to install GTK4,
WebKitGTK 6.0, ACL, polkit and networking runtime packages. It does not download
Skein source, select `main`, or install a compiler. `bash install.sh --dry-run`
previews the plan without changing the system. Keep the extracted folder intact.

Existing custom service/config layouts outside the supported system installation
may need separate migration. The Linux GUI uses the repository's experimental
`purego` backend; successful cross-compilation does not establish that it renders
correctly on every Linux desktop. No native Linux runtime was available on the
Windows build host. Receiver configuration, source-authority checks and return
routes still need physical end-to-end verification with the Windows prototype.

To rebuild on the Windows development PC while on `subnet`:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build-linux-receiver.ps1
```

The packager includes both CPU architectures by default and packages the current
working copy, including uncommitted changes. It does not commit, push or publish.
