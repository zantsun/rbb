<script lang="ts">
  import { sayChat } from "./wails";
  import { t } from "./i18n.svelte";
  import { KIND_CHAT, type LogLine, type HlRule } from "./types";
  import LogView from "./LogView.svelte";

  let { live }: { live: LogLine[] } = $props();

  // Per-tab search, debounced.
  let searchInput = $state("");
  let searchQuery = $state("");
  let dTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const v = searchInput;
    clearTimeout(dTimer);
    dTimer = setTimeout(() => (searchQuery = v.trim()), 250);
    return () => clearTimeout(dTimer);
  });

  // Say to chat as the server.
  let msg = $state("");
  let sendErr = $state("");
  async function send() {
    const m = msg.trim();
    if (!m) return;
    msg = "";
    sendErr = "";
    try {
      await sayChat(m);
    } catch (e) {
      // Keep the text so it is not lost; the error is also echoed to the console.
      if (!msg) msg = m;
      sendErr = e instanceof Error ? e.message : String(e);
    }
  }
  function onKey(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      send();
    }
  }

  // --- Highlight filters (persisted locally) ---
  const FILTERS_KEY = "rbb.chat.filters";
  interface Filter {
    field: HlRule["field"];
    value: string;
    color: "warn" | "accent";
  }
  // Filters saved by earlier versions used Russian field values; map them.
  const LEGACY: Record<string, Filter["field"]> = { слово: "word", ник: "name" };
  let filters = $state<Filter[]>(
    loadJSON<Filter[]>(FILTERS_KEY, []).map((f) => ({ ...f, field: LEGACY[f.field] ?? f.field })),
  );

  let rules = $derived<HlRule[]>(
    filters.map((f) => ({ field: f.field, value: f.value, cls: f.color === "warn" ? "hl" : "hl2" })),
  );

  function addFilter() {
    filters = [...filters, { field: "word", value: "", color: filters.length % 2 === 0 ? "warn" : "accent" }];
    save();
  }
  function removeFilter(i: number) {
    filters = filters.filter((_, idx) => idx !== i);
    save();
  }
  function toggleColor(i: number) {
    filters[i].color = filters[i].color === "warn" ? "accent" : "warn";
    save();
  }
  function save() {
    try {
      localStorage.setItem(FILTERS_KEY, JSON.stringify(filters));
    } catch (_) {
      /* storage unavailable */
    }
  }
  function loadJSON<T>(key: string, fallback: T): T {
    try {
      const raw = localStorage.getItem(key);
      return raw ? (JSON.parse(raw) as T) : fallback;
    } catch (_) {
      return fallback;
    }
  }
</script>

<div class="workarea">
  <div class="maincol">
    <div class="searchbar">
      <input placeholder={t("chat.search")} bind:value={searchInput} />
    </div>
    <LogView kind={KIND_CHAT} {live} query={searchQuery} chat {rules} />
    <div class="inputbar">
      <input placeholder={t("chat.input")} bind:value={msg} onkeydown={onKey} />
      {#if sendErr}<span class="act-err" style="align-self:center">{sendErr}</span>{/if}
      <button class="send" onclick={send} disabled={!msg.trim()}>{t("chat.send")}</button>
    </div>
  </div>

  <div class="rpanel">
    <div class="sect">
      <h4>{t("chat.filters")}</h4>
      <div class="muted" style="margin-bottom:8px">
        {t("chat.filtersHint")}
      </div>
      <div style="display:flex;flex-direction:column;gap:8px">
        {#each filters as f, i (i)}
          <div class="act-row">
            <button
              class="dot"
              style={`background:var(--${f.color === "warn" ? "warn" : "accent"});border:none;cursor:pointer`}
              title={t("chat.color")}
              aria-label={t("chat.color")}
              onclick={() => toggleColor(i)}
            ></button>
            <select bind:value={f.field} onchange={save}>
              <option value="word">{t("filter.word")}</option>
              <option value="steamid">{t("filter.steamid")}</option>
              <option value="name">{t("filter.name")}</option>
            </select>
            <input class="minput" placeholder={t("common.value")} bind:value={f.value} oninput={save} />
            <button class="chip" onclick={() => removeFilter(i)} title={t("common.remove")}>✕</button>
          </div>
        {/each}
        <button class="btn ghost" style="align-self:flex-start" onclick={addFilter}>{t("chat.filterAdd")}</button>
      </div>
    </div>
  </div>
</div>
