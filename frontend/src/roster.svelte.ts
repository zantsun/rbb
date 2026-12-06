import type { OnlinePlayer, TeamMember } from "./types";
import type { PlayerSteamInfo } from "./wails";

// Session state for the Players tab that must survive tab switches. The Players
// component unmounts when you leave the tab, so keeping this here (module scope)
// means the fetched online roster, Steam info, cached teams and the current
// selection are not lost and need not be re-fetched on every return.
export const roster = $state<{
  online: OnlinePlayer[];
  steamInfo: Record<string, PlayerSteamInfo>;
  teams: Record<string, { at: number; members: TeamMember[] }>;
  selectedId: string | null;
}>({
  online: [],
  steamInfo: {},
  teams: {},
  selectedId: null,
});
