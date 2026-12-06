<script lang="ts">
  import { onMount } from "svelte";
  import {
    listServers,
    addServer,
    updateServer,
    deleteServer,
    setActiveServer,
    getSettings,
    setNotify,
    setAutostart,
    setMinimizeToTray,
    openLogsFolder,
    collectCrashReport,
    getSteamSettings,
    setSteamEnabled,
    setSteamKey,
    getCommands,
    setCommands,
    setLanguage,
  } from "./wails";
  import { applyLang, i18n, LANGS, t, type Key, type Lang } from "./i18n.svelte";
  import type { ServerView } from "./types";

  let { onchanged, focus = 0 }: { onchanged: () => void; focus?: number } = $props();

  let sub = $state<"servers" | "interface" | "commands" | "app">("servers");

  // Command templates (shared with the Bans/Players action buttons).
  const CMD_FIELDS: { key: string; label: Key }[] = [
    { key: "playerlist", label: "tpl.playerlist" },
    { key: "teaminfo", label: "tpl.teaminfo" },
    { key: "ban", label: "tpl.ban" },
    { key: "unban", label: "tpl.unban" },
    { key: "mute", label: "tpl.mute" },
    { key: "unmute", label: "tpl.unmute" },
    { key: "kick", label: "tpl.kick" },
    { key: "say", label: "tpl.say" },
  ];
  let commands = $state<Record<string, string>>({});
  let cmdSaved = $state(false);

  async function loadCommands() {
    try {
      commands = await getCommands();
    } catch (_) {
      commands = {};
    }
  }

  async function saveCommandsClick() {
    try {
      await setCommands(commands);
      cmdSaved = true;
      setTimeout(() => (cmdSaved = false), 2000);
    } catch (e) {
      error = String(e);
    }
  }

  // "Add server" in the top menu switches to the Servers sub-tab.
  $effect(() => {
    void focus;
    sub = "servers";
  });

  // App settings (notifications / startup).
  let notifyEnabled = $state(false);
  let keywordsText = $state("");
  let autostart = $state(false);
  let minimizeToTray = $state(true);

  // Steam Web API: enabled flag + whether a key is stored (the key itself is
  // never read back from the backend).
  let steamEnabled = $state(false);
  let steamHasKey = $state(false);
  let steamKey = $state("");

  async function loadSettings() {
    try {
      const s = await getSettings();
      notifyEnabled = s.notifyEnabled;
      keywordsText = (s.notifyKeywords ?? []).join(", ");
      autostart = s.autostart;
      minimizeToTray = s.minimizeToTray;
    } catch (_) {
      /* bindings not ready */
    }
    await loadSteam();
  }

  async function loadSteam() {
    try {
      const s = await getSteamSettings();
      steamEnabled = s.enabled;
      steamHasKey = s.hasKey;
    } catch (_) {
      /* bindings not ready */
    }
  }

  async function toggleSteam() {
    try {
      await setSteamEnabled(steamEnabled);
    } catch (e) {
      error = String(e);
      steamEnabled = !steamEnabled;
    }
  }

  async function saveSteamKey() {
    try {
      await setSteamKey(steamKey.trim());
      steamKey = ""; // never keep the key in the UI after saving
      await loadSteam();
    } catch (e) {
      error = String(e);
    }
  }

  function keywords(): string[] {
    return keywordsText
      .split(/[,\n]/)
      .map((s) => s.trim())
      .filter(Boolean);
  }

  async function saveNotify() {
    try {
      await setNotify(notifyEnabled, keywords());
    } catch (e) {
      error = String(e);
    }
  }

  async function toggleAutostart() {
    try {
      await setAutostart(autostart);
    } catch (e) {
      error = String(e);
      autostart = !autostart;
    }
  }

  async function toggleTray() {
    try {
      await setMinimizeToTray(minimizeToTray);
    } catch (e) {
      error = String(e);
    }
  }

  // The UI switches at once; the backend stores the choice and retitles the tray.
  async function changeLanguage(lang: Lang) {
    applyLang(lang);
    try {
      await setLanguage(lang);
    } catch (e) {
      error = String(e);
    }
  }

  // Diagnostics (sanitized application log).
  let crashPath = $state("");

  async function openLogs() {
    try {
      await openLogsFolder();
    } catch (e) {
      error = String(e);
    }
  }

  async function makeCrashReport() {
    try {
      crashPath = await collectCrashReport();
    } catch (e) {
      error = String(e);
    }
  }

  let servers = $state<ServerView[]>([]);
  let editingId = $state<string | null>(null); // null = add mode
  let name = $state("");
  let address = $state("");
  let password = $state("");
  let tls = $state(false);
  let error = $state("");
  let busy = $state(false);

  let isEdit = $derived(editingId !== null);
  let canSubmit = $derived(name.trim() !== "" && address.trim() !== "" && (isEdit || password !== ""));

  async function load() {
    try {
      servers = await listServers();
    } catch (_) {
      servers = [];
    }
  }

  function resetForm() {
    editingId = null;
    name = "";
    address = "";
    password = "";
    tls = false;
    error = "";
  }

  function startEdit(s: ServerView) {
    editingId = s.id;
    name = s.name;
    address = s.address;
    password = ""; // kept unless re-entered
    tls = s.tls;
    error = "";
  }

  async function submit() {
    error = "";
    busy = true;
    try {
      if (isEdit && editingId) {
        await updateServer(editingId, name.trim(), address.trim(), password, tls);
      } else {
        await addServer(name.trim(), address.trim(), password, tls);
      }
      resetForm();
      await load();
      onchanged();
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  async function remove(s: ServerView) {
    busy = true;
    try {
      await deleteServer(s.id);
      if (editingId === s.id) resetForm();
      await load();
      onchanged();
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  async function activate(s: ServerView) {
    busy = true;
    try {
      await setActiveServer(s.id);
      await load();
      onchanged();
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    load();
    loadSettings();
    loadCommands();
  });
</script>

<div class="subtabs">
  <button class="subtab" class:active={sub === "servers"} onclick={() => (sub = "servers")}>
    {t("set.servers")}
  </button>
  <button class="subtab" class:active={sub === "interface"} onclick={() => (sub = "interface")}>
    {t("set.interface")}
  </button>
  <button class="subtab" class:active={sub === "commands"} onclick={() => (sub = "commands")}>
    {t("set.commands")}
  </button>
  <button class="subtab" class:active={sub === "app"} onclick={() => (sub = "app")}>
    {t("set.app")}
  </button>
</div>

<div class="settings">
  {#if sub === "servers"}
    <h2>{t("set.servers")}</h2>

    {#if servers.length === 0}
      <div class="muted-hint" style="margin-bottom:var(--sp-3)">
        {t("set.noServers")}
      </div>
    {:else}
      {#each servers as s (s.id)}
        <div class="card">
          <span class="dot" class:on={s.active}></span>
          <div>
            <div class="name">{s.name}</div>
            <div class="addr">{s.address}{s.tls ? " · wss" : ""}</div>
          </div>
          <div class="spacer"></div>
          {#if s.active}
            <span class="badge on">{t("set.active")}</span>
          {:else}
            <button class="iconbtn" disabled={busy} onclick={() => activate(s)}>{t("set.makeActive")}</button>
          {/if}
          <button class="iconbtn" disabled={busy} onclick={() => startEdit(s)}>{t("set.edit")}</button>
          <button class="iconbtn danger" disabled={busy} onclick={() => remove(s)}>{t("set.delete")}</button>
        </div>
      {/each}
    {/if}

    <h3>{isEdit ? t("set.editConn") : t("set.addConn")}</h3>
    <div class="form">
      <div class="field">
        <label for="srv-name">{t("set.srvName")}</label>
        <input id="srv-name" placeholder={t("set.srvNamePh")} bind:value={name} />
      </div>
      <div class="row2">
        <div class="field">
          <label for="srv-addr">{t("set.address")}</label>
          <input id="srv-addr" placeholder="203.0.113.10:28016" bind:value={address} />
        </div>
        <div class="field">
          <label for="srv-tls">TLS</label>
          <select id="srv-tls" bind:value={tls}>
            <option value={false}>{t("set.tlsNo")}</option>
            <option value={true}>{t("set.tlsYes")}</option>
          </select>
        </div>
      </div>
      <div class="field">
        <label for="srv-pass">{isEdit ? t("set.passwordKeep") : t("set.password")}</label>
        <input id="srv-pass" type="password" placeholder="••••••••" bind:value={password} />
      </div>

      {#if error}
        <div class="muted-hint" style="color:var(--accent);margin-bottom:var(--sp-2)">{error}</div>
      {/if}

      <div style="display:flex;gap:var(--sp-2);margin-top:var(--sp-2)">
        <button class="btn" disabled={!canSubmit || busy} onclick={submit}>
          {isEdit ? t("common.save") : t("set.add")}
        </button>
        {#if isEdit}
          <button class="btn ghost" disabled={busy} onclick={resetForm}>{t("common.cancel")}</button>
        {/if}
      </div>
    </div>
  {:else if sub === "interface"}
    <h2>{t("set.interface")}</h2>
    <h3>{t("set.language")}</h3>
    <div class="form">
      <div class="field">
        <label for="ui-lang">{t("set.languageHint")}</label>
        <select id="ui-lang" value={i18n.lang} onchange={(e) => changeLanguage((e.currentTarget as HTMLSelectElement).value as Lang)}>
          {#each LANGS as l (l.code)}<option value={l.code}>{l.label}</option>{/each}
        </select>
      </div>
      {#if error}
        <div class="muted-hint" style="color:var(--accent)">{error}</div>
      {/if}
    </div>
  {:else if sub === "commands"}
    <h2>{t("set.commands")}</h2>
    <h3>{t("set.templates")}</h3>
    <div class="form">
      <div class="muted-hint" style="margin-bottom:var(--sp-3)">
        {t("set.templatesHint")}
        <br />{t("set.placeholders")} {"{steamid}"}, {"{time}"}, {"{reason}"}, {"{name}"}, {"{text}"}.
      </div>
      {#each CMD_FIELDS as f (f.key)}
        <div class="field">
          <label for={"cmd-" + f.key}>{t(f.label)}</label>
          <input id={"cmd-" + f.key} bind:value={commands[f.key]} />
        </div>
      {/each}
      <div style="display:flex;gap:var(--sp-2);align-items:center;margin-top:var(--sp-2)">
        <button class="btn" onclick={saveCommandsClick}>{t("common.save")}</button>
        {#if cmdSaved}<span class="muted-hint">{t("common.saved")}</span>{/if}
      </div>
    </div>
  {:else}
    <h2>{t("set.app")}</h2>

    <h3>{t("set.notifications")}</h3>
    <div class="form">
      <label class="switch">
        <input type="checkbox" bind:checked={notifyEnabled} onchange={saveNotify} />
        <span class="track"></span>
        {t("set.notifyOn")}
      </label>
      <div class="muted-hint" style="margin-top:var(--sp-2)">
        {t("set.notifyHint")}
      </div>
    </div>

    <h3>Steam Web API</h3>
    <div class="form">
      <label class="switch">
        <input type="checkbox" bind:checked={steamEnabled} onchange={toggleSteam} />
        <span class="track"></span>
        {t("set.steamOn")}
      </label>
      <div class="field" style="margin-top:var(--sp-3)">
        <label for="steam-key">{t("set.steamKey")}</label>
        <input
          id="steam-key"
          type="password"
          placeholder={t("set.steamKeyPh")}
          bind:value={steamKey}
          onchange={saveSteamKey}
        />
      </div>
      <div class="muted-hint">
        {steamHasKey ? t("set.steamKeySaved") : t("set.steamKeyMissing")}
        {t("set.steamHint")}
      </div>
    </div>

    <h3>{t("set.startup")}</h3>
    <div class="form">
      <label class="switch">
        <input type="checkbox" bind:checked={autostart} onchange={toggleAutostart} />
        <span class="track"></span>
        {t("set.autostart")}
      </label>
      <label class="switch" style="margin-top:var(--sp-3)">
        <input type="checkbox" bind:checked={minimizeToTray} onchange={toggleTray} />
        <span class="track"></span>
        {t("set.tray")}
      </label>
      <div class="muted-hint" style="margin-top:var(--sp-3)">
        {t("set.trayHint")}
      </div>
    </div>

    <h3>{t("set.diagnostics")}</h3>
    <div class="form">
      <div style="display:flex;gap:var(--sp-2)">
        <button class="btn ghost" onclick={openLogs}>{t("set.openLogs")}</button>
        <button class="btn ghost" onclick={makeCrashReport}>{t("set.crash")}</button>
      </div>
      {#if crashPath}
        <div class="muted-hint" style="margin-top:var(--sp-3)">{t("set.crashSaved", { path: crashPath })}</div>
      {:else}
        <div class="muted-hint" style="margin-top:var(--sp-3)">
          {t("set.crashHint")}
        </div>
      {/if}
    </div>
  {/if}
</div>
