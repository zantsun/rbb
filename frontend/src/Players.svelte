<script lang="ts">
  import { onMount } from "svelte";
  import {
    listPlayers,
    setPlayerNote,
    refreshOnlinePlayers,
    refreshPlayerSteam,
    teamInfo,
    listBans,
    mutePlayer,
    banPlayer,
    buildCommand,
    openURL,
  } from "./wails";
  import { fmtDate, fmtDuration, fmtRemaining, type BanView, type PlayerView, type TeamMember } from "./types";
  import { roster } from "./roster.svelte";
  import { t, type Key } from "./i18n.svelte";

  let query = $state("");

  // Marker palette: the value is stored in the DB, the first entry means no marker.
  const COLORS: { value: string; hex: string; title: Key }[] = [
    { value: "", hex: "", title: "mark.none" },
    { value: "red", hex: "#c0392b", title: "mark.red" },
    { value: "orange", hex: "#d68910", title: "mark.orange" },
    { value: "green", hex: "#8fd15a", title: "mark.green" },
    { value: "blue", hex: "#4a90d9", title: "mark.blue" },
    { value: "purple", hex: "#9b59b6", title: "mark.purple" },
  ];
  const hexOf = (v: string) => COLORS.find((c) => c.value === v)?.hex ?? "";

  // online / steamInfo / teams / selectedId live in the roster store so they
  // survive tab switches (this component unmounts when you leave the tab).
  let stored = $state<PlayerView[]>([]);
  // In-force sanctions by steamid, from the store (the Bans tab lifts them).
  let banOf = $state<Record<string, BanView>>({});
  let muteOf = $state<Record<string, BanView>>({});
  let notes = $state<Record<string, { color: string; note: string }>>({});

  let onlineOpen = $state(true);
  let storedOpen = $state(true);
  let onlineBusy = $state(false);

  let openDrop = $state<string | null>(null);
  let team = $state<TeamMember[] | null>(null); // null = not fetched yet
  let teamBusy = $state(false);
  let teamErr = $state(false);

  // Ban/mute dialog: time and reason are chosen here, with a live preview
  // of the exact command.
  type ActKind = "mute" | "ban";
  let confirmAction = $state<null | { kind: ActKind; steamId: string; name: string; time: string; reason: string }>(null);
  let preview = $state("");
  let actBusy = $state(false);
  let actErr = $state("");

  // The spec goes into the command's {time} verbatim, so it does not depend on
  // the UI language; the backend parses it into the stored expiry.
  const TIME_OPTIONS: Record<ActKind, { label: Key; spec: string }[]> = {
    mute: [
      { label: "time.1h", spec: "1h" },
      { label: "time.6h", spec: "6h" },
      { label: "time.1d", spec: "1d" },
      { label: "time.perm", spec: "permanent" },
    ],
    ban: [
      { label: "time.1d", spec: "1d" },
      { label: "time.7d", spec: "7d" },
      { label: "time.30d", spec: "30d" },
      { label: "time.perm", spec: "permanent" },
    ],
  };

  // Ensure a note entry exists for a steamid (seeding from the stored record).
  function seedNote(id: string, color = "", note = "") {
    if (!notes[id]) notes[id] = { color, note };
  }

  // The roster store outlives this component: seed notes for it before the first
  // render, since the template binds notes[steamId].note directly.
  for (const p of roster.online) seedNote(p.steamId);
  if (roster.selectedId) seedNote(roster.selectedId);

  async function reloadStored() {
    try {
      const list = await listPlayers();
      for (const p of list) seedNote(p.steamId, p.color, p.note);
      stored = list;
    } catch (_) {
      stored = [];
    }
  }

  async function reloadBans() {
    let bans: BanView[] = [];
    try {
      bans = await listBans();
    } catch (_) {
      /* store not ready */
    }
    const now = Date.now();
    const bansNow: Record<string, BanView> = {};
    const mutesNow: Record<string, BanView> = {};
    for (const b of bans) {
      if (b.expiresAt !== 0 && b.expiresAt <= now) continue; // expired
      if (b.type === "RBB") bansNow[b.steamId] = b;
      else if (b.type === "MUTE") mutesNow[b.steamId] = b;
    }
    banOf = bansNow;
    muteOf = mutesNow;
  }

  async function refreshOnline() {
    onlineBusy = true;
    try {
      const list = await refreshOnlinePlayers();
      for (const p of list) seedNote(p.steamId);
      roster.online = list;
    } catch (_) {
      roster.online = [];
    } finally {
      onlineBusy = false;
    }
  }

  let saveTimers: Record<string, ReturnType<typeof setTimeout>> = {};
  function saveNote(id: string) {
    seedNote(id);
    const n = notes[id];
    clearTimeout(saveTimers[id]);
    saveTimers[id] = setTimeout(() => setPlayerNote(id, n.color, n.note).catch(() => {}), 300);
  }
  function setColor(id: string, value: string) {
    seedNote(id);
    notes[id].color = value;
    openDrop = null;
    setPlayerNote(id, value, notes[id].note).catch(() => {});
  }
  function toggleDrop(id: string, e: MouseEvent) {
    e.stopPropagation();
    openDrop = openDrop === id ? null : id;
  }

  function select(id: string) {
    if (id === roster.selectedId) return; // re-clicking the same row sends nothing
    seedNote(id);
    roster.selectedId = id;
    actErr = "";
    loadTeam();
  }

  // Steam ban counts for a table cell; zero when not fetched yet.
  function vacCell(id: string): { v: number; zero: boolean } {
    const s = roster.steamInfo[id];
    return { v: s ? s.numVacBans : 0, zero: !s || s.numVacBans === 0 };
  }
  function gameCell(id: string): { v: number; zero: boolean } {
    const s = roster.steamInfo[id];
    return { v: s ? s.numGameBans : 0, zero: !s || s.numGameBans === 0 };
  }

  async function refreshSteam() {
    const id = roster.selectedId;
    if (!id) return;
    try {
      const got = await refreshPlayerSteam([id]);
      roster.steamInfo = { ...roster.steamInfo, ...got };
    } catch (_) {
      /* Steam API off or no key */
    }
  }

  // Teammates are fetched automatically whenever a player is selected; a reply
  // for a player who is no longer selected is dropped.
  // A team fetched within TEAM_TTL is reused, so flipping between players (or
  // tabs) does not resend teaminfo; failures are not cached and retry next time.
  const TEAM_TTL = 60_000;

  async function loadTeam() {
    const id = roster.selectedId;
    if (!id) return;
    const cached = roster.teams[id];
    if (cached && Date.now() - cached.at < TEAM_TTL) {
      team = cached.members;
      teamErr = false;
      teamBusy = false;
      return;
    }
    team = null;
    teamBusy = true;
    let got: TeamMember[] = [];
    let failed = false;
    try {
      got = await teamInfo(id);
      roster.teams[id] = { at: Date.now(), members: got };
    } catch (_) {
      failed = true;
    }
    if (roster.selectedId !== id) return;
    team = got;
    teamErr = failed;
    teamBusy = false;
  }

  // Derived selected player, merging online + stored + steam info.
  let selected = $derived.by(() => {
    const id = roster.selectedId;
    if (!id) return null;
    const on = roster.online.find((p) => p.steamId === id);
    const st = stored.find((p) => p.steamId === id);
    const si = roster.steamInfo[id];
    return {
      steamId: id,
      name: on?.name ?? st?.displayName ?? id,
      online: !!on,
      ping: on?.ping ?? 0,
      ip: on?.ip ?? "",
      connectedSeconds: on?.connectedSeconds ?? 0,
      lastSeen: st?.lastSeen ?? 0,
      country: si?.country ?? "",
      profileUrl: si?.profileUrl || `https://steamcommunity.com/profiles/${id}`,
      numVacBans: si?.numVacBans ?? 0,
      numGameBans: si?.numGameBans ?? 0,
      ban: banOf[id] ?? null,
      mute: muteOf[id] ?? null,
    };
  });

  function ask(kind: ActKind) {
    const s = selected;
    if (!s) return;
    actErr = "";
    preview = "";
    confirmAction = { kind, steamId: s.steamId, name: s.name, time: TIME_OPTIONS[kind][0].spec, reason: "" };
  }

  // Live preview from the backend, so it shows exactly the command that will
  // run (quoting included); a stale reply for older input is dropped.
  let previewSeq = 0;
  $effect(() => {
    const a = confirmAction;
    if (!a) return;
    const vars = { steamid: a.steamId, name: a.name, time: a.time, reason: a.reason };
    const seq = ++previewSeq;
    buildCommand(a.kind, vars)
      .then((p) => {
        if (seq === previewSeq) preview = p;
      })
      .catch(() => {});
  });

  // On failure the dialog stays open with the error; on success it closes and
  // the buttons turn inactive once the new sanction is reloaded.
  async function doConfirm() {
    const a = confirmAction;
    if (!a || actBusy) return;
    actBusy = true;
    actErr = "";
    try {
      if (a.kind === "mute") await mutePlayer(a.steamId, a.name, a.time, a.reason);
      else await banPlayer(a.steamId, a.name, a.time, a.reason);
      confirmAction = null;
    } catch (e) {
      actErr = errText(e);
    } finally {
      actBusy = false;
      await reloadBans();
    }
  }

  function errText(e: unknown): string {
    return e instanceof Error ? e.message : String(e);
  }

  function copy(text: string) {
    navigator.clipboard?.writeText(text).catch(() => {});
  }

  function matches(id: string, name: string): boolean {
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return name.toLowerCase().includes(q) || id.toLowerCase().includes(q);
  }

  let shownOnline = $derived(roster.online.filter((p) => matches(p.steamId, p.name)));
  let shownStored = $derived(stored.filter((p) => matches(p.steamId, p.displayName)));

  onMount(() => {
    if (roster.selectedId) loadTeam();
    reloadStored();
    reloadBans();
    const t = setInterval(() => {
      reloadStored();
      reloadBans();
    }, 5000);
    const closeDrop = () => (openDrop = null);
    window.addEventListener("click", closeDrop);
    return () => {
      clearInterval(t);
      window.removeEventListener("click", closeDrop);
    };
  });
</script>

{#snippet sharedCells(id: string, scope: string)}
  {@const vac = vacCell(id)}
  {@const game = gameCell(id)}
  {@const drop = scope + ":" + id}
  <td class={vac.zero ? "zero" : "num"}>{vac.zero ? 0 : vac.v}</td>
  <td class={game.zero ? "zero" : "num"}>{game.zero ? 0 : game.v}</td>
  <td class={banOf[id] ? "num" : "zero"}>{banOf[id] ? 1 : 0}</td>
  <td class={"center " + (muteOf[id] ? "warn" : "zero")}>{muteOf[id] ? t("common.yes") : t("common.no")}</td>
  <td>
    <div class="cdrop">
      <button class="cdrop-btn" onclick={(e) => toggleDrop(drop, e)}>
        <span class="sq" class:none={!notes[id]?.color} style={hexOf(notes[id]?.color ?? "") ? `background:${hexOf(notes[id].color)}` : ""}></span>
        <span class="caret">▾</span>
      </button>
      {#if openDrop === drop}
        <div class="cdrop-menu">
          {#each COLORS as c}
            <button class="sq" class:none={c.value === ""} style={c.hex ? `background:${c.hex}` : ""} title={t(c.title)} aria-label={t(c.title)} onclick={() => setColor(id, c.value)}></button>
          {/each}
        </div>
      {/if}
    </div>
  </td>
  <td><input class="minput" placeholder={t("players.note")} bind:value={notes[id].note} oninput={() => saveNote(id)} onclick={(e) => e.stopPropagation()} /></td>
{/snippet}

<div class="workarea">
  <div class="maincol" style="grid-template-rows:auto 1fr">
    <div class="searchbar">
      <input placeholder={t("players.filter")} bind:value={query} />
    </div>
    <div class="scrollarea">
      <!-- Online list -->
      <div class="listhead">
        <button class="collapse-btn" onclick={() => (onlineOpen = !onlineOpen)}>{onlineOpen ? "▾" : "▸"}</button>
        <span class="title">{t("players.online")}</span>
        <span class="badge on">{roster.online.length}</span>
        <div class="spacer"></div>
        <button class="btn ghost accent" disabled={onlineBusy} onclick={refreshOnline}>
          {onlineBusy ? t("players.refreshing") : t("players.refresh")}
        </button>
      </div>
      {#if onlineOpen}
        <table>
          <thead>
            <tr>
              <th>#</th><th>{t("col.name")}</th><th>SteamID</th><th>{t("col.country")}</th><th>IP</th>
              <th>VAC</th><th>Game</th><th>RBB</th><th class="center">Muted</th><th>{t("col.marker")}</th><th>{t("col.comment")}</th>
            </tr>
          </thead>
          <tbody>
            {#if shownOnline.length === 0}
              <tr><td colspan="11" class="muted" style="text-align:center">{t("players.pressRefresh")}</td></tr>
            {:else}
              {#each shownOnline as p, i (p.steamId)}
                <tr class:sel={roster.selectedId === p.steamId} onclick={() => select(p.steamId)}>
                  <td>{i + 1}</td>
                  <td>{p.name}</td>
                  <td class="mono">{p.steamId}</td>
                  <td>{roster.steamInfo[p.steamId]?.country || "—"}</td>
                  <td class="mono">{p.ip}</td>
                  {@render sharedCells(p.steamId, "on")}
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      {/if}

      <!-- Stored list -->
      <div class="listhead">
        <button class="collapse-btn" onclick={() => (storedOpen = !storedOpen)}>{storedOpen ? "▾" : "▸"}</button>
        <span class="title">{t("players.stored")}</span>
        <span class="badge">{stored.length}</span>
        <div class="spacer"></div>
      </div>
      {#if storedOpen}
        <table>
          <thead>
            <tr>
              <th>#</th><th>{t("col.name")}</th><th>SteamID</th>
              <th>VAC</th><th>Game</th><th>RBB</th><th class="center">Muted</th><th>{t("col.marker")}</th><th>{t("col.comment")}</th><th>{t("col.lastSeen")}</th>
            </tr>
          </thead>
          <tbody>
            {#if shownStored.length === 0}
              <tr><td colspan="10" class="muted" style="text-align:center">{t("players.none")}</td></tr>
            {:else}
              {#each shownStored as p, i (p.steamId)}
                <tr class:sel={roster.selectedId === p.steamId} onclick={() => select(p.steamId)}>
                  <td>{i + 1}</td>
                  <td>{p.displayName}</td>
                  <td class="mono">{p.steamId}</td>
                  {@render sharedCells(p.steamId, "st")}
                  <td class="mono" style="white-space:nowrap">{fmtDate(p.lastSeen)}</td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      {/if}
    </div>
  </div>

  <!-- Player info panel -->
  <div class="rpanel pinfo">
    {#if !selected}
      <div class="muted">{t("player.pick")}</div>
    {:else}
      <div class="sect">
        <h4>{t("player.title")}</h4>
        <div style="font-weight:600;font-size:14px;margin-bottom:6px">{selected.name}</div>
        <div class="kv"><span class="k">SteamID</span><span class="v">{selected.steamId}</span></div>
        <div class="kv"><span class="k">{t("player.connected")}</span><span class="v">{selected.online ? t("player.connectedYes", { dur: fmtDuration(selected.connectedSeconds) }) : t("player.connectedNo")}</span></div>
        {#if selected.online}
          <div class="kv"><span class="k">{t("player.ping")}</span><span class="v">{selected.ping} ms</span></div>
          <div class="kv"><span class="k">IP</span><span class="v">{selected.ip || "—"}</span></div>
        {/if}
        <div class="kv"><span class="k">{t("player.country")}</span><span class="v">{selected.country || "—"}</span></div>
      </div>

      <div class="sect">
        <h4>{t("player.checks")}</h4>
        <div class="kv"><span class="k">VAC</span><span class={"v " + (selected.numVacBans ? "num" : "zero")}>{selected.numVacBans}</span></div>
        <div class="kv"><span class="k">Game</span><span class={"v " + (selected.numGameBans ? "num" : "zero")}>{selected.numGameBans}</span></div>
        <div class="kv"><span class="k">RBB</span><span class={"v " + (selected.ban ? "num" : "zero")}>{selected.ban ? 1 : 0}</span></div>
        <button class="btn ghost" style="margin-top:8px" onclick={refreshSteam}>{t("player.refreshSteam")}</button>
      </div>

      <div class="sect">
        <h4>{t("player.team")}</h4>
        {#if teamBusy}
          <div class="muted">{t("player.teamLoading")}</div>
        {:else if team && team.length > 0}
          <div style="display:flex;flex-direction:column;gap:4px">
            {#each team as m (m.steamId)}
              <div class="act-row"><span>{m.name || "—"}{m.leader ? " 👑" : ""}</span><span class="muted mono">{m.steamId}</span></div>
            {/each}
          </div>
        {:else if team && teamErr}
          <div class="muted">{t("player.teamError")}</div>
        {:else if team}
          <div class="muted">{t("player.teamNone")}</div>
        {/if}
      </div>

      <div class="sect">
        <h4>{t("player.copy")}</h4>
        <div class="copybtns">
          <button class="chip" onclick={() => copy(selected.steamId)}>SteamID</button>
          <button class="chip" onclick={() => copy(selected.ip)}>IP</button>
          <button class="chip" onclick={() => copy(selected.name)}>{t("player.copyName")}</button>
          <button class="chip" onclick={() => openURL(selected.profileUrl)}>{t("player.profile")}</button>
        </div>
      </div>

      <div class="sect">
        <h4>{t("player.actions")}</h4>
        <div class="act-btns">
          <button class="btn danger" disabled={!!selected.ban} onclick={() => ask("ban")}>{t("player.ban")}</button>
          <button class="btn warn" disabled={!!selected.ban || !!selected.mute} onclick={() => ask("mute")}>{t("player.mute")}</button>
        </div>
        {#if selected.ban}
          <div class="act-state">{t("player.banned", { left: fmtRemaining(selected.ban.expiresAt) })}{selected.ban.reason ? " · " + selected.ban.reason : ""}</div>
        {/if}
        {#if selected.mute}
          <div class="act-state">{t("player.muted", { left: fmtRemaining(selected.mute.expiresAt) })}{selected.mute.reason ? " · " + selected.mute.reason : ""}</div>
        {/if}
        {#if selected.ban || selected.mute}
          <div class="muted" style="margin-top:4px">{t("player.liftHint")}</div>
        {/if}
      </div>

      <div class="sect">
        <h4>{t("player.comment")}</h4>
        <textarea placeholder={t("player.commentPh")} bind:value={notes[selected.steamId].note} oninput={() => saveNote(selected.steamId)}></textarea>
      </div>
    {/if}
  </div>
</div>

{#if confirmAction}
  <div class="modal">
    <div class="dialog">
      <h3>{confirmAction.kind === "ban" ? t("act.banTitle") : t("act.muteTitle")}</h3>
      <div class="muted">{confirmAction.name} ({confirmAction.steamId})</div>
      <div class="field">
        <label for="act-time">{t("act.time")}</label>
        <select id="act-time" bind:value={confirmAction.time}>
          {#each TIME_OPTIONS[confirmAction.kind] as o (o.spec)}<option value={o.spec}>{t(o.label)}</option>{/each}
        </select>
      </div>
      <div class="field">
        <label for="act-reason">{t("common.reason")}</label>
        <input id="act-reason" placeholder={t("act.reasonPh")} bind:value={confirmAction.reason} />
      </div>
      {#if preview}
        <div class="muted" style="margin-bottom:4px">{t("act.command")}</div>
        <div class="cmdline">{preview}</div>
      {/if}
      {#if actErr}
        <div class="act-err" style="margin-bottom:var(--sp-3)">{t("act.failed", { msg: actErr })}</div>
      {/if}
      <div class="row">
        <button class="btn ghost" disabled={actBusy} onclick={() => { confirmAction = null; actErr = ""; }}>{t("common.cancel")}</button>
        <button class={"btn " + (confirmAction.kind === "ban" ? "danger" : "warn")} disabled={actBusy} onclick={doConfirm}>
          {actBusy ? t("act.sending") : confirmAction.kind === "ban" ? t("act.doBan") : t("act.doMute")}
        </button>
      </div>
    </div>
  </div>
{/if}
