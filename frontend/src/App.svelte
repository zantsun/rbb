<script lang="ts">
  import { onMount } from "svelte";
  import {
    getStatus,
    onLog,
    searchLogs,
    listServers,
    setActiveServer,
    getAppInfo,
    openURL,
    getSettings,
    setLanguage,
  } from "./wails";
  import { applyLang, detectLang, isLang, t } from "./i18n.svelte";
  import { KIND_CONSOLE, KIND_CHAT, type LogLine, type ServerView } from "./types";
  import { roster } from "./roster.svelte";
  import Console from "./Console.svelte";
  import Chat from "./Chat.svelte";
  import Players from "./Players.svelte";
  import Bans from "./Bans.svelte";
  import Settings from "./Settings.svelte";

  const CAP = 2000;

  let view = $state<"console" | "chat" | "players" | "bans" | "settings">("console");
  let servers = $state<ServerView[]>([]);
  let connected = $state(false);
  let activeName = $state("");
  let activeAddr = $state("");
  let setupErr = $state("");
  let menuOpen = $state(false);
  let epoch = $state(0);
  let settingsFocus = $state(0); // bump to force Settings onto the Servers sub-tab

  let appVersion = $state("");
  let appRepo = $state("https://github.com/zantsun/rbb");
  let appAuthor = $state("zantsun");

  let consoleLines = $state<LogLine[]>([]);
  let chatLines = $state<LogLine[]>([]);
  let buffer: LogLine[] = [];

  let hasServers = $derived(servers.length > 0);

  function flush() {
    if (buffer.length === 0) return;
    const batch = buffer;
    buffer = [];
    for (const line of batch) {
      if (line.kind === KIND_CHAT) chatLines.push(line);
      else consoleLines.push(line);
    }
    if (consoleLines.length > CAP) consoleLines.splice(0, consoleLines.length - CAP);
    if (chatLines.length > CAP) chatLines.splice(0, chatLines.length - CAP);
  }

  function setView(v: typeof view) {
    view = v;
    menuOpen = false;
  }

  async function loadServers() {
    try {
      servers = await listServers();
    } catch (_) {
      servers = [];
    }
  }

  async function refreshStatus() {
    try {
      const s = await getStatus();
      connected = Boolean(s.connected);
      activeName = String(s.activeName ?? "");
      activeAddr = String(s.address ?? "");
      setupErr = String(s.setupErr ?? "");
    } catch (_) {
      /* bindings not ready */
    }
  }

  async function reseed() {
    consoleLines = [];
    chatLines = [];
    buffer = [];
    try {
      const [c, ch] = await Promise.all([
        searchLogs(KIND_CONSOLE, "", false, CAP),
        searchLogs(KIND_CHAT, "", false, CAP),
      ]);
      consoleLines = c.reverse();
      chatLines = ch.reverse();
    } catch (_) {
      /* no active server yet */
    }
  }

  async function afterServerChange() {
    // The online roster belongs to a specific server; drop it on a switch.
    roster.online = [];
    roster.steamInfo = {};
    roster.teams = {};
    roster.selectedId = null;
    await Promise.all([loadServers(), refreshStatus()]);
    await reseed();
    epoch++;
  }

  async function selectServer(id: string) {
    menuOpen = false;
    try {
      await setActiveServer(id);
    } catch (_) {
      return;
    }
    await afterServerChange();
  }

  function toggleMenu(e: MouseEvent) {
    e.stopPropagation();
    menuOpen = !menuOpen;
  }

  function openAddServer() {
    settingsFocus++;
    setView("settings");
  }

  // The backend config holds the language; on first run it is empty and the
  // system language is adopted and saved.
  async function initLanguage() {
    try {
      const s = await getSettings();
      if (isLang(s.language)) {
        applyLang(s.language);
      } else {
        const lang = detectLang();
        applyLang(lang);
        await setLanguage(lang);
      }
    } catch (_) {
      /* bindings not ready */
    }
  }

  onMount(() => {
    initLanguage();
    loadServers();
    refreshStatus();
    reseed();
    getAppInfo()
      .then((i) => {
        appVersion = i.version;
        appRepo = i.repo;
        appAuthor = i.author;
      })
      .catch(() => {});

    const off = onLog((line) => buffer.push(line));
    const flushTimer = setInterval(flush, 100);
    const statusTimer = setInterval(() => {
      refreshStatus();
      loadServers();
    }, 3000);
    const closeMenu = () => (menuOpen = false);
    window.addEventListener("click", closeMenu);

    return () => {
      off();
      clearInterval(flushTimer);
      clearInterval(statusTimer);
      window.removeEventListener("click", closeMenu);
    };
  });
</script>

<div class="app">
  <aside class="sidebar">
    <div class="brand"><span class="logo">R</span> Rust Big Brother</div>
    <nav class="nav">
      <button class="nav-item" class:active={view === "console"} onclick={() => setView("console")}>
        <span class="ico">▣</span> {t("nav.console")}
      </button>
      <button class="nav-item" class:active={view === "chat"} onclick={() => setView("chat")}>
        <span class="ico">💬</span> {t("nav.chat")}
      </button>
      <button class="nav-item" class:active={view === "players"} onclick={() => setView("players")}>
        <span class="ico">👥</span> {t("nav.players")}
      </button>
      <button class="nav-item" class:active={view === "bans"} onclick={() => setView("bans")}>
        <span class="ico">⛔</span> {t("nav.bans")}
      </button>
    </nav>
    <div class="nav-spacer"></div>
    <div class="nav-sep"></div>
    <nav class="nav">
      <button class="nav-item" class:active={view === "settings"} onclick={() => setView("settings")}>
        <span class="ico">⚙</span> {t("nav.settings")}
      </button>
    </nav>
  </aside>

  <div class="main">
    <header class="head">
    <div class="topbar">
      <div class="server-select">
        <button class="server-btn" onclick={toggleMenu}>
          <span class="dot" class:on={connected}></span>
          <span>{activeName || (hasServers ? t("top.pickServer") : t("top.noServers"))}</span>
          {#if hasServers}
            <span class="srv-addr">{connected ? activeAddr || t("top.connected") : t("top.disconnected")}</span>
          {/if}
          <span class="caret">▾</span>
        </button>
        {#if menuOpen}
          <div class="server-menu">
            {#each servers as s (s.id)}
              <button class="mrow" onclick={() => selectServer(s.id)}>
                <span class="dot" class:on={s.active && connected}></span>
                <span class="mcol">
                  <span>{s.name}</span>
                  <span class="muted">{s.address}</span>
                </span>
              </button>
            {/each}
            <button class="mrow add" onclick={openAddServer}>
              {t("top.addServer")}
            </button>
          </div>
        {/if}
      </div>
    </div>

    {#if setupErr}
      <div class="banner">{t("top.error", { msg: setupErr })}</div>
    {/if}
    </header>

    <div class="content">
      {#if view === "settings"}
        <Settings onchanged={afterServerChange} focus={settingsFocus} />
      {:else if !hasServers}
        <div class="empty">
          {t("app.noServers")}
        </div>
      {:else}
        {#key epoch}
          {#if view === "console"}
            <Console live={consoleLines} />
          {:else if view === "chat"}
            <Chat live={chatLines} />
          {:else if view === "players"}
            <Players />
          {:else}
            <Bans />
          {/if}
        {/key}
      {/if}
    </div>

    <!-- Footer: version and credits -->
    <div class="footer">
      <div style="flex:1"></div>
      <div class="credits">
        <span>v{appVersion || "0.1.0"}</span>
        <span>·</span>
        <button class="link" onclick={() => openURL(appRepo)} title={appRepo}>{appAuthor} · GitHub</button>
      </div>
    </div>
  </div>
</div>
