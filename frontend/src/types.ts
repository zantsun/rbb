import { locale, t } from "./i18n.svelte";

export interface LogLine {
  kind: number; // 0 console, 1 chat
  time: number; // unix millis
  type: string;
  steamId: string;
  username: string;
  text: string;
}

export interface PlayerView {
  steamId: string;
  displayName: string;
  firstSeen: number;
  lastSeen: number;
  color: string;
  note: string;
}

export interface ServerView {
  id: string;
  name: string;
  address: string;
  tls: boolean;
  active: boolean;
}

// One online player from RefreshOnlinePlayers (parsed `playerlist`).
export interface OnlinePlayer {
  steamId: string;
  name: string;
  ping: number;
  address: string;
  ip: string;
  connectedSeconds: number;
  health: number;
}

// One team member from TeamInfo (parsed `teaminfo`).
export interface TeamMember {
  steamId: string;
  name: string;
  leader: boolean;
}

// One ban row from ListBans. expiresAt is unix millis, 0 = permanent.
export interface BanView {
  id: number;
  steamId: string;
  name: string;
  type: string; // RBB | VAC | GAME
  issuedAt: number;
  expiresAt: number;
  reason: string;
  active: boolean;
}

// A highlight rule paints matching log rows with a CSS class (.hl / .hl2).
export interface HlRule {
  field: "word" | "steamid" | "name";
  value: string;
  cls: "hl" | "hl2";
}

export const KIND_CONSOLE = 0;
export const KIND_CHAT = 1;

export function fmtTime(ms: number): string {
  if (!ms) return "";
  return new Date(ms).toLocaleTimeString(locale(), { hour12: false });
}

export function fmtDate(ms: number): string {
  if (!ms) return "";
  return new Date(ms).toLocaleString(locale(), { hour12: false });
}

// fmtRemaining renders the time left until an expiry (unix millis). 0 means a
// permanent sanction; a past expiry reads as expired.
export function fmtRemaining(expiresAt: number, now = Date.now()): string {
  if (!expiresAt) return t("dur.forever");
  const s = Math.floor((expiresAt - now) / 1000);
  if (s <= 0) return t("dur.expired");
  return fmtDuration(s, false);
}

// fmtDuration renders a count of seconds as a short "1d 2h" / "1h 20m" string
// in the UI language; with withSeconds, durations under a minute show seconds.
export function fmtDuration(sec: number, withSeconds = true): string {
  if (!sec || sec < 0) return "—";
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return t("dur.dh", { d, h });
  if (h > 0) return t("dur.hm", { h, m });
  if (m > 0 || !withSeconds) return t("dur.m", { m });
  return t("dur.s", { s: sec });
}
