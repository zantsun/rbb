<script lang="ts">
  import { onMount } from "svelte";
  import { listBans, removeBan } from "./wails";
  import { t } from "./i18n.svelte";
  import { fmtDate, fmtRemaining, type BanView } from "./types";

  let query = $state("");

  let bans = $state<BanView[]>([]);
  let confirmId = $state<number | null>(null);
  let busy = $state(false);
  let removeErr = $state("");

  async function reload() {
    try {
      bans = await listBans();
    } catch (_) {
      bans = [];
    }
  }

  async function doRemove() {
    const id = confirmId;
    confirmId = null;
    if (id == null) return;
    busy = true;
    removeErr = "";
    try {
      await removeBan(id);
      await reload();
    } catch (e) {
      // The sanction stays active when the server did not take the command.
      removeErr = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  let shown = $derived(
    bans.filter((b) => {
      const q = query.trim().toLowerCase();
      if (!q) return true;
      return b.name.toLowerCase().includes(q) || b.steamId.toLowerCase().includes(q) || b.reason.toLowerCase().includes(q);
    }),
  );

  let confirmBan = $derived(confirmId == null ? null : bans.find((b) => b.id === confirmId) ?? null);

  // RBB bans and mutes are issued by this app and can be lifted here; VAC/GAME
  // rows are external and informational.
  const OWN = new Set(["RBB", "MUTE"]);
  const typeLabel = (type: string) =>
    type === "RBB" ? t("bans.type.RBB") : type === "MUTE" ? t("bans.type.MUTE") : type === "GAME" ? "Game" : type;
  const TYPE_CLASS: Record<string, string> = { RBB: "rbb", MUTE: "mute", VAC: "vac", GAME: "vac" };

  onMount(() => {
    reload();
    const t = setInterval(reload, 5000);
    return () => clearInterval(t);
  });
</script>

<div class="workarea no-right">
  <div class="maincol" style="grid-template-rows:auto 1fr;border-right:none">
    <div class="searchbar">
      <input placeholder={t("bans.filter")} bind:value={query} />
    </div>
    <div class="scrollarea">
      <div class="listhead">
        <span class="title">{t("bans.title")}</span>
        <span class="badge">{bans.length}</span>
        <div class="spacer"></div>
        {#if removeErr}<span class="act-err">{t("bans.notLifted", { msg: removeErr })}</span>{:else}<span class="muted">{t("bans.local")}</span>{/if}
      </div>
      <table>
        <thead>
          <tr><th>{t("col.player")}</th><th>SteamID</th><th>{t("col.type")}</th><th>{t("col.issued")}</th><th>{t("col.reason")}</th><th>{t("col.left")}</th><th></th></tr>
        </thead>
        <tbody>
          {#if shown.length === 0}
            <tr><td colspan="7" class="muted" style="text-align:center">{t("bans.empty")}</td></tr>
          {:else}
            {#each shown as b (b.id)}
              <tr>
                <td>{b.name || "—"}</td>
                <td class="mono">{b.steamId}</td>
                <td><span class={"badge " + (TYPE_CLASS[b.type] ?? "")}>{typeLabel(b.type)}</span></td>
                <td class="mono">{OWN.has(b.type) ? fmtDate(b.issuedAt) : "—"}</td>
                <td>{b.reason || "—"}</td>
                <td class="mono">{OWN.has(b.type) ? fmtRemaining(b.expiresAt) : "—"}</td>
                <td>
                  {#if OWN.has(b.type)}
                    <button class="btn ghost" disabled={busy} onclick={() => (confirmId = b.id)}>{t("bans.lift")}</button>
                  {:else}
                    <span class="muted">{t("bans.external")}</span>
                  {/if}
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
  </div>
</div>

{#if confirmBan}
  <div class="modal">
    <div class="dialog">
      <h3>{confirmBan.type === "MUTE" ? t("bans.liftMute") : t("bans.liftBan")}</h3>
      <div class="muted">
        {confirmBan.name || "—"} ({confirmBan.steamId})<br />
        {t("bans.reason", { reason: confirmBan.reason || "—" })}
      </div>
      <div class="row">
        <button class="btn ghost" onclick={() => (confirmId = null)}>{t("common.cancel")}</button>
        <button class="btn danger" onclick={doRemove}>{t("bans.lift")}</button>
      </div>
    </div>
  </div>
{/if}
