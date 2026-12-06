<script lang="ts">
  import { searchLogs } from "./wails";
  import { t } from "./i18n.svelte";
  import { fmtTime, type LogLine, type HlRule } from "./types";

  let { kind, live, query = "", chat = false, rules = [] }: {
    kind: number;
    live: LogLine[];
    query?: string;
    chat?: boolean;
    rules?: HlRule[];
  } = $props();

  // First matching rule wins; empty rule values are ignored.
  function hlClass(line: LogLine): string {
    for (const r of rules) {
      const v = r.value.trim().toLowerCase();
      if (!v) continue;
      let hit = false;
      if (r.field === "steamid") hit = line.steamId.toLowerCase().includes(v);
      else if (r.field === "name") hit = line.username.toLowerCase().includes(v);
      else hit = line.text.toLowerCase().includes(v) || line.username.toLowerCase().includes(v);
      if (hit) return r.cls;
    }
    return "";
  }

  let results = $state<LogLine[] | null>(null); // null = live mode

  // Run a search whenever the (already debounced) query changes.
  $effect(() => {
    const q = query.trim();
    if (q === "") {
      results = null;
      return;
    }
    let cancelled = false;
    searchLogs(kind, q, false, 2000)
      .then((r) => {
        if (!cancelled) results = r;
      })
      .catch(() => {
        if (!cancelled) results = [];
      });
    return () => {
      cancelled = true;
    };
  });

  let rows = $derived(results ?? live);

  let container: HTMLDivElement;
  let atBottom = true;

  function onScroll() {
    if (!container) return;
    atBottom = container.scrollHeight - container.scrollTop - container.clientHeight < 40;
  }

  // Autoscroll the live tail when the user is already at the bottom.
  $effect(() => {
    void live.length;
    if (results === null && atBottom && container) {
      queueMicrotask(() => (container.scrollTop = container.scrollHeight));
    }
  });
</script>

<div class="rows" bind:this={container} onscroll={onScroll}>
  {#if rows.length === 0}
    <div class="empty">{results !== null ? t("log.notFound") : t("log.empty")}</div>
  {:else}
    <!-- Unkeyed: identical lines (same ms, text, steamid) are legitimate and a keyed each would throw. -->
    {#each rows as line}
      {@const hl = hlClass(line)}
      <div class="logrow" class:console={!chat} class:hl={hl === "hl"} class:hl2={hl === "hl2"}>
        <span class="ts">{fmtTime(line.time)}</span>
        {#if chat}
          <span class="who">{line.username}:</span>
          <span class="txt">{line.text}</span>
        {:else}
          <span class="txt">{line.text}</span>
        {/if}
      </div>
    {/each}
  {/if}
</div>
