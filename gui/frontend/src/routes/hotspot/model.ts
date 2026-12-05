export type SubnetRoute = { peer: string; prefix: string };
export type SubnetConfig = { local_prefix: string; interface: string; accepted: SubnetRoute[] | null };

export function parseApprovals(text: string): SubnetRoute[] {
  const rows = text.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
  if (rows.length > 8) throw new Error("Approve at most eight subnets.");
  return rows.map((line, index) => {
    const parts = line.split(/\s+/);
    if (parts.length !== 2 || !/^[0-9a-f]{16}$/i.test(parts[0]) || !/^\d{1,3}(\.\d{1,3}){3}\/\d{1,2}$/.test(parts[1])) {
      throw new Error(`Line ${index + 1}: enter a peer ID followed by an IPv4 subnet.`);
    }
    return { peer: parts[0].toLowerCase(), prefix: parts[1] };
  });
}

export function formatApprovals(routes: SubnetRoute[] | null | undefined): string {
  return (routes ?? []).map((r) => `${r.peer} ${r.prefix}`).join("\n");
}
