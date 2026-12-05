import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, Eye, EyeOff, ExternalLink, Radio, RefreshCw, ShieldCheck, Wifi } from "lucide-react";
import { toast } from "sonner";
import { AppService, ConnectionService, NetworkService, errText } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { formatApprovals, parseApprovals } from "./model";
import { hotspotService } from "./service";

export function Hotspot() {
  const cache = useQueryClient();
  const platform = useQuery({ queryKey: ["app-platform"], queryFn: () => AppService.Platform() });
  const windows = platform.data === "windows";
  const status = useQuery({ queryKey: ["hotspot-status"], queryFn: hotspotService.status, enabled: windows, refetchInterval: 4000, retry: false });
  const config = useQuery({ queryKey: ["hotspot-config"], queryFn: hotspotService.config, retry: false });
  const mesh = useQuery({ queryKey: ["hotspot-mesh"], queryFn: () => NetworkService.Status(), refetchInterval: 5000 });
  const [name, setName] = useState("Skein");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [approvals, setApprovals] = useState("");
  const [dirty, setDirty] = useState(false);
  useEffect(() => { if (config.data && !dirty) setApprovals(formatApprovals(config.data.accepted)); }, [config.data, dirty]);
  const refresh = async () => { await Promise.all([cache.invalidateQueries({ queryKey: ["hotspot-status"] }), cache.invalidateQueries({ queryKey: ["hotspot-config"] }), cache.invalidateQueries({ queryKey: ["hotspot-mesh"] })]); };
  const action = useMutation({
    mutationFn: async (kind: "start" | "stop" | "share" | "unshare" | "save" | "connect") => {
      if (kind === "start") { const result = await hotspotService.start(name, password); if (!result.supported) throw new Error(result.reason || "Windows hotspot is unavailable."); return; }
      if (kind === "stop") { await hotspotService.stop(); return; }
      if (kind === "connect") { await ConnectionService.Connect(); return; }
      if (!config.data) throw new Error("Load the daemon configuration before changing mesh access.");
      const next = { ...config.data, accepted: kind === "save" ? parseApprovals(approvals) : (config.data.accepted ?? []) };
      if (kind === "share") {
        if (status.data?.state !== "on" || !status.data.prefix || !status.data.interface) throw new Error("Start the hotspot, then refresh until Windows reports one unambiguous hotspot network.");
        next.local_prefix = status.data.prefix; next.interface = status.data.interface;
      }
      if (kind === "unshare") { next.local_prefix = ""; next.interface = ""; }
      await hotspotService.save(next);
      if (kind === "save") setDirty(false);
    },
    onSuccess: async () => { await refresh(); toast.success("Hotspot settings updated."); },
    onError: async (error) => { toast.error(errText(error)); await refresh(); },
  });
  const native = status.data;
  const running = native?.state === "on";
  const canStop = running || !!native?.managed;
  const shared = !!config.data?.local_prefix;
  const connected = mesh.data?.connection.state === "connected";
  const sharingMatches = shared && running && config.data?.local_prefix === native?.prefix && config.data?.interface === native?.interface;
  const copy = async (text: string) => { try { await navigator.clipboard.writeText(text); toast.success("Copied."); } catch { toast.error("Copy failed. Select and copy the text manually."); } };
  const busy = action.isPending;
  return (
    <div className="mx-auto max-w-5xl space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div><div className="mono-label mb-2 text-[var(--accent)]">LOCAL CONNECTION · WINDOWS</div><h1 className="text-2xl font-medium tracking-tight">Hotspot</h1><p className="mt-1 text-sm text-[var(--text-muted)]">Let nearby devices use your mesh through this PC.</p></div>
        <Button variant="outline" disabled={busy} onClick={() => void refresh()}><RefreshCw size={15} />Refresh</Button>
      </div>
      {action.isError && <p role="alert" className="rounded-md border border-[var(--danger)] bg-[var(--surface)] p-3 text-sm text-[var(--danger)]">{errText(action.error)}</p>}
      <div className="grid gap-4 md:grid-cols-2">
        <Card><CardHeader><CardTitle className="flex items-center gap-2"><Wifi size={18} />Wi-Fi hotspot</CardTitle></CardHeader><CardContent className="space-y-4">
          <p role="status" className="text-sm">{!windows ? platform.isPending ? "Checking platform…" : "Hotspot control is Windows-only." : status.isPending ? "Checking Windows…" : status.isError ? "Windows hotspot status unavailable" : running ? `Running · ${native?.name}` : native?.state === "external" ? "Windows Mobile Hotspot is running" : native?.state === "off" ? "Stopped" : native?.state ?? "Unknown"}</p>
          {status.isError && <p role="alert" className="text-sm text-[var(--danger)]">{errText(status.error)}</p>}
          {native?.reason && <p className="text-sm text-[var(--text-muted)]">{native.reason}</p>}
          <label className="block text-sm">Network name<Input className="mt-1" value={canStop ? native?.name || name : name} maxLength={32} disabled={canStop || busy} onChange={(e) => setName(e.target.value)} autoComplete="off" /></label>
          <label className="block text-sm" htmlFor="hotspot-password">Password</label>
          <div className="flex gap-2"><Input id="hotspot-password" value={password} type={showPassword ? "text" : "password"} minLength={8} maxLength={63} disabled={canStop || busy} onChange={(e) => setPassword(e.target.value)} placeholder="8–63 characters" autoComplete="new-password" /><Button variant="ghost" size="icon" aria-label={showPassword ? "Hide password" : "Show password"} onClick={() => setShowPassword(!showPassword)}>{showPassword ? <EyeOff size={16} /> : <Eye size={16} />}</Button><Button variant="ghost" size="icon" aria-label="Copy password" disabled={!password} onClick={() => void copy(password)}><Copy size={16} /></Button></div>
          <div className="flex flex-wrap gap-2"><Button disabled={busy || !windows || !native?.supported || (!canStop && (native?.state === "external" || !name || password.length < 8))} onClick={() => action.mutate(canStop ? "stop" : "start")}><Radio size={15} />{busy ? "Working…" : canStop ? "Stop hotspot" : "Start hotspot"}</Button><Button variant="outline" disabled={!windows || busy} onClick={() => void hotspotService.settings().catch((e) => toast.error(errText(e)))}><ExternalLink size={15} />Windows settings</Button></div>
          <p className="text-xs text-[var(--text-muted)]">Mesh-only Wi-Fi on 192.168.137.0/24. Internet is not shared. Keep Skein running in the tray; quitting the app stops its hotspot. Turn off Windows Mobile Hotspot before starting here.</p>
        </CardContent></Card>
        <Card><CardHeader><CardTitle className="flex items-center gap-2"><ShieldCheck size={18} />Mesh access</CardTitle></CardHeader><CardContent className="space-y-4">
          <p role="status" className="text-sm">{config.isPending ? "Loading mesh configuration…" : config.isError ? mesh.data ? "Mesh access unavailable" : "Daemon unavailable" : !shared ? "Not sharing with the mesh" : !sharingMatches ? "Waiting for the hotspot network · connect a device and refresh" : !connected ? "Configured · mesh disconnected" : "Forwarding configured · test access from a connected device"}</p>
          {config.isError && <p role="alert" className="text-sm text-[var(--danger)]">{errText(config.error)}</p>}
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm"><dt className="text-[var(--text-muted)]">Hotspot subnet</dt><dd className="font-mono break-all">{native?.prefix || "Not detected"}</dd><dt className="text-[var(--text-muted)]">Interface</dt><dd className="break-all">{native?.interface || "Not detected"}</dd><dt className="text-[var(--text-muted)]">Gateway peer ID</dt><dd className="font-mono break-all">{mesh.data?.id || "Unavailable"}</dd></dl>
          <p className="text-sm text-[var(--text-muted)]">Join this Wi-Fi from a device first, then enable mesh access when the subnet appears. On each remote peer you want to reach, approve this PC’s peer ID and hotspot subnet. Clients need no Skein app. Connections use IPv4 addresses; automatic service discovery is separate.</p>
          <div className="flex flex-wrap gap-2"><Button disabled={busy || !windows || !running || !native?.prefix || !config.data} onClick={() => action.mutate("share")}>Enable mesh access</Button><Button variant="outline" disabled={busy || !shared} onClick={() => action.mutate("unshare")}>Disable mesh access</Button>{!connected && <Button variant="outline" disabled={busy || !mesh.data || mesh.data.connection.state === "connecting"} onClick={() => action.mutate("connect")}>Connect mesh</Button>}</div>
          {mesh.data?.connection.last_error && <p role="alert" className="text-sm text-[var(--danger)]">{mesh.data.connection.last_error}</p>}
          <p className="text-xs text-[var(--text-muted)]">Changing mesh access briefly reconnects an active mesh. A paused mesh stays paused. Readiness must be checked from a hotspot client.</p>
        </CardContent></Card>
      </div>
      <Card><CardHeader><CardTitle>Trusted hotspot gateways</CardTitle></CardHeader><CardContent className="space-y-3">
        <p className="text-sm text-[var(--text-muted)]">Allow clients behind these peers to reach this device. Enter one peer ID and subnet per line. Approve only networks that peer is allowed to represent. Overlapping local networks are rejected.</p>
        <label htmlFor="hotspot-approvals" className="block text-sm">Peer ID and IPv4 subnet</label><textarea id="hotspot-approvals" className="min-h-28 w-full rounded-md border border-[var(--border)] bg-[var(--bg)] p-3 font-mono text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]" value={approvals} onChange={(e) => { setApprovals(e.target.value); setDirty(true); }} placeholder="0123456789abcdef 192.168.137.0/24" spellCheck={false} disabled={busy || !config.data} />
        <Button disabled={busy || !dirty || !config.data} onClick={() => action.mutate("save")}>Save approvals and reconnect</Button>
      </CardContent></Card>
      <Card><CardHeader><CardTitle>Connected devices <span className="font-mono text-[var(--text-muted)]">{native?.clients?.length ?? "—"}</span></CardTitle></CardHeader><CardContent>
        {!native?.clients?.length ? <p className="text-sm text-[var(--text-muted)]">{running ? "No clients reported by Windows. Join this Wi-Fi network from a phone or laptop." : "Start the hotspot to connect nearby devices."}</p> : <ul className="divide-y divide-[var(--border)]">{native.clients.map((client) => <li className="flex flex-wrap justify-between gap-2 py-3 text-sm" key={client.id || client.mac || client.hostname}><span>{client.hostname || "Unnamed device"}</span><span className="font-mono text-[var(--text-muted)]">{[client.ip, client.mac].filter(Boolean).join(" · ") || "Address pending"}</span></li>)}</ul>}
      </CardContent></Card>
    </div>
  );
}
