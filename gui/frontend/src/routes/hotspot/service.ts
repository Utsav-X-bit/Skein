// Named calls avoid touching the user's existing generated binding files.
import { Call } from "@wailsio/runtime";
import type { SubnetConfig } from "./model";

export type HotspotStatus = {
  supported: boolean; state: string; name: string; managed: boolean;
  clients: { id?: string; ip?: string; mac: string; hostname: string }[] | null;
  interface: string; prefix: string; reason: string;
};
const method = "github.com/Utsav-X-bit/skein/gui/services.HotspotService.";
export const hotspotService = {
  status: () => Call.ByName(method + "Status") as Promise<HotspotStatus>,
  start: (name: string, password: string) => Call.ByName(method + "Start", { name, password }) as Promise<HotspotStatus>,
  stop: () => Call.ByName(method + "Stop") as Promise<HotspotStatus>,
  config: () => Call.ByName(method + "Config") as Promise<SubnetConfig>,
  save: (config: SubnetConfig) => Call.ByName(method + "Save", config) as Promise<void>,
  settings: () => Call.ByName(method + "OpenSettings") as Promise<void>,
};
