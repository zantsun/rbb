<script lang="ts">
  import { runCommand } from "./wails";
  import { t, type Key } from "./i18n.svelte";
  import { KIND_CONSOLE, type LogLine } from "./types";
  import LogView from "./LogView.svelte";

  let { live }: { live: LogLine[] } = $props();

  // Per-tab search, debounced before it reaches the log view.
  let searchInput = $state("");
  let searchQuery = $state("");
  let dTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const v = searchInput;
    clearTimeout(dTimer);
    dTimer = setTimeout(() => (searchQuery = v.trim()), 250);
    return () => clearTimeout(dTimer);
  });

  // Command input + autocompletion over a small static command catalogue.
  let cmd = $state("");
  let inputEl: HTMLInputElement | undefined;
  let hintsOpen = $state(false);

  const CATALOG: { name: string; desc: Key }[] = [
    { name: "serverinfo", desc: "cmd.serverinfo" },
    { name: "playerlist", desc: "cmd.playerlist" },
    { name: "save", desc: "cmd.save" },
    { name: "teaminfo", desc: "cmd.teaminfo" },
    { name: "banid", desc: "cmd.banid" },
    { name: "unban", desc: "cmd.unban" },
    { name: "mute", desc: "cmd.mute" },
    { name: "unmute", desc: "cmd.unmute" },
    { name: "kick", desc: "cmd.kick" },
    { name: "say", desc: "cmd.say" },
    { name: "env.time", desc: "cmd.envtime" },
    { name: "weather.rain", desc: "cmd.rain" },
    { name: "oxide.reload *", desc: "cmd.oxreload" },
    { name: "oxide.plugins", desc: "cmd.oxplugins" },
    { name: "global.quit", desc: "cmd.quit" },
  ];

  let hints = $derived.by(() => {
    const q = cmd.trim().toLowerCase();
    if (!q) return [] as typeof CATALOG;
    return CATALOG.filter((c) => c.name.toLowerCase().startsWith(q) && c.name.toLowerCase() !== q).slice(0, 8);
  });

  function pickHint(name: string) {
    cmd = name + " ";
    hintsOpen = false;
    inputEl?.focus();
  }

  async function send() {
    const c = cmd.trim();
    if (!c) return;
    cmd = "";
    hintsOpen = false;
    try {
      await runCommand(c);
    } catch (_) {
      /* the error is echoed into the console log by the backend path */
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      send();
    } else if (e.key === "Escape") {
      hintsOpen = false;
    }
  }

  // --- Command presets (persisted locally) ---
  const PRESETS_KEY = "rbb.console.presets";
  const DEFAULT_PRESETS = ["serverinfo", "playerlist", "save", "oxide.reload *", "env.time 12"];
  let presets = $state<string[]>(loadJSON(PRESETS_KEY, DEFAULT_PRESETS));

  function usePreset(p: string) {
    cmd = p;
    inputEl?.focus();
  }

  function addPreset() {
    const p = prompt(t("console.presetPrompt"));
    if (p && p.trim()) {
      presets = [...presets, p.trim()];
      saveJSON(PRESETS_KEY, presets);
    }
  }

  function removePreset(i: number) {
    presets = presets.filter((_, idx) => idx !== i);
    saveJSON(PRESETS_KEY, presets);
  }

  // --- Notification rules (persisted locally; UI + storage only) ---
  const RULES_KEY = "rbb.console.rules";
  interface Rule {
    kind: "word" | "regex";
    value: string;
    target: "chat" | "console" | "logs";
  }
  // Rules saved by earlier versions used Russian values; map them to the keys.
  const LEGACY: Record<string, string> = { слово: "word", чат: "chat", консоль: "console", логи: "logs" };
  let rules = $state<Rule[]>(
    loadJSON<Rule[]>(RULES_KEY, []).map((r) => ({
      ...r,
      kind: (LEGACY[r.kind] ?? r.kind) as Rule["kind"],
      target: (LEGACY[r.target] ?? r.target) as Rule["target"],
    })),
  );

  function addRule() {
    rules = [...rules, { kind: "word", value: "", target: "chat" }];
    saveJSON(RULES_KEY, rules);
  }

  function removeRule(i: number) {
    rules = rules.filter((_, idx) => idx !== i);
    saveJSON(RULES_KEY, rules);
  }

  function saveRules() {
    saveJSON(RULES_KEY, rules);
  }

  function loadJSON<T>(key: string, fallback: T): T {
    try {
      const raw = localStorage.getItem(key);
      return raw ? (JSON.parse(raw) as T) : fallback;
    } catch (_) {
      return fallback;
    }
  }

  function saveJSON(key: string, value: unknown) {
    try {
      localStorage.setItem(key, JSON.stringify(value));
    } catch (_) {
      /* storage unavailable */
    }
  }
</script>

<div class="workarea">
  <div class="maincol">
    <div class="searchbar">
      <input placeholder={t("console.search")} bind:value={searchInput} />
    </div>
    <LogView kind={KIND_CONSOLE} {live} query={searchQuery} />
    <div class="inputbar">
      {#if hintsOpen && hints.length > 0}
        <div class="hints">
          {#each hints as h (h.name)}
            <button class="hint" onmousedown={() => pickHint(h.name)}>
              <span>{h.name}</span><span class="desc">{t(h.desc)}</span>
            </button>
          {/each}
        </div>
      {/if}
      <input
        bind:this={inputEl}
        bind:value={cmd}
        placeholder={t("console.input")}
        onkeydown={onKey}
        onfocus={() => (hintsOpen = true)}
        oninput={() => (hintsOpen = true)}
        onblur={() => setTimeout(() => (hintsOpen = false), 120)}
      />
      <button class="send" onclick={send} disabled={!cmd.trim()}>{t("console.run")}</button>
    </div>
  </div>

  <div class="rpanel">
    <div class="sect">
      <h4>{t("console.presets")}</h4>
      <div class="copybtns">
        {#each presets as p, i (p + i)}
          <button class="chip" onclick={() => usePreset(p)} oncontextmenu={(e) => { e.preventDefault(); removePreset(i); }} title={t("console.presetHint")}>{p}</button>
        {/each}
        <button class="chip" onclick={addPreset}>{t("console.presetAdd")}</button>
      </div>
    </div>

    <div class="sect">
      <h4>{t("console.rules")}</h4>
      <div class="muted" style="margin-bottom:8px">
        {t("console.rulesHint")}
      </div>
      <div style="display:flex;flex-direction:column;gap:6px">
        {#each rules as r, i (i)}
          <div class="act-row">
            <select bind:value={r.kind} onchange={saveRules}>
              <option value="word">{t("rule.word")}</option>
              <option value="regex">{t("rule.regex")}</option>
            </select>
            <input class="minput" placeholder={t("common.value")} bind:value={r.value} onchange={saveRules} />
            <select bind:value={r.target} onchange={saveRules}>
              <option value="chat">{t("rule.chat")}</option>
              <option value="console">{t("rule.console")}</option>
              <option value="logs">{t("rule.logs")}</option>
            </select>
            <button class="chip" onclick={() => removeRule(i)} title={t("common.remove")}>✕</button>
          </div>
        {/each}
        <button class="btn ghost" style="align-self:flex-start" onclick={addRule}>{t("console.ruleAdd")}</button>
      </div>
    </div>
  </div>
</div>
