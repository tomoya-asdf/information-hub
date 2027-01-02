<script lang="ts">
  import { onMount } from 'svelte';
  import { errorMessage, type HubEvent } from '$lib/api';
  import { localDay, totals, summary, shiftMonth } from '$lib/activity';

  let {collection, options, revision, event}: {
    collection: string; options: Record<string, unknown>;
    revision: number; event?: HubEvent
  } = $props();
  const date = $derived(String(options.dayField ?? 'day'));
  const field = $derived(String(options.countField ?? 'times'));
  let today = $state(localDay());
  let selected = $state('');
  const current = $derived(today.slice(0,7));
  const month = $derived(selected || current);
  let counts = $state.raw(new Map<string,number>());
  let loading = $state(true);
  let failure = $state('');
  let refresh = $state(0);
  const stats = $derived(summary(counts, today, month));
  const diff = $derived(stats.total - stats.prior);

  onMount(() => {
    const tick = () => { today = localDay(); };
    const focus = () => { tick(); refresh++; };
    const timer = setInterval(tick, 15000);
    window.addEventListener('focus', focus);
    return () => { clearInterval(timer); window.removeEventListener('focus', focus); };
  });
  $effect(() => {
    void revision; void refresh;
    if (event?.collection === collection) void event.id;
    let cancelled = false;
    loading = true;
    totals(collection, date, field, today, () => cancelled)
      .then(value => { if (!cancelled) { counts = value; failure = ''; } })
      .catch(e => { if (!cancelled) failure = errorMessage(e); })
      .finally(() => { if (!cancelled) loading = false; });
    return () => { cancelled = true; };
  });
  function move(by: number) {
    const next = shiftMonth(month, by);
    selected = next === current ? '' : next;
  }
</script>

<div class="activity-widget" aria-busy={loading}>
  {#if failure}
    <p class="error-box" role="alert">{failure}</p><button onclick={() => refresh++}>再読み込み</button>
  {:else}
    <div class="stats">
      <div>連続実施<strong>{stats.streak} 日</strong><small>{stats.elapsed === 1 ? '昨日まで' : '今日時点'}</small></div>
      <div>前回から<strong>{stats.elapsed === null ? '—' : stats.elapsed + ' 日'}</strong><small>{stats.last || '記録なし'}</small></div>
    </div>
    <div class="nav">
      <button aria-label="前の月" onclick={() => move(-1)}>‹</button>
      <b>{month.slice(0,4)}年{Number(month.slice(-2))}月</b>
      <button disabled={!selected} onclick={() => selected = ''}>今月</button>
      <button aria-label="次の月" disabled={month >= current} onclick={() => move(1)}>›</button>
    </div>
    <div class="stats">
      <div>実施率<strong>{stats.rate}%</strong><small>{stats.active} / {stats.denominator} 日{month === current ? '（今日まで）' : ''}</small></div>
      <div>合計回数<strong>{stats.total} 回</strong><small>前月 {stats.prior} 回（{diff > 0 ? '+' : ''}{diff}）</small></div>
    </div>
    <div class="calendar">
      {#each '日月火水木金土'.split('') as label}<small>{label}</small>{/each}
      {#each stats.cells as cell, i}
        <div class="cell" class:now={today === cell.date} class:future={cell.date > today}
          style:grid-column-start={i === 0 ? stats.offset + 1 : undefined}
          data-level={Math.min(cell.n, 4)} title={cell.date + (cell.date > today ? '' : '・' + cell.n + '回')}>
          {i+1}<b>{cell.n ? cell.n + '回' : ''}</b>
        </div>
      {/each}
    </div>
    <div class="legend">{#each ['未記録','1回','2回','3回','4回以上'] as text,i}
      <span data-level={i}>{text}</span>
    {/each}</div>
  {/if}
</div>

<style>
  .activity-widget { padding: 5px; font-size: 13px; font-variant-numeric: tabular-nums; }
  .nav,.legend { display:flex; justify-content:center; align-items:center; gap:10px; }
  strong,small { display:block; }
  strong { font-size:20px; color:var(--ink); line-height:1.4; }
  button { border:1px solid var(--line-control); background:var(--surface); border-radius:10px; min-width:36px; min-height:34px; padding:4px 8px; cursor:pointer; }
  button:disabled { opacity:.45; cursor:default; }
  .nav { margin:10px 0; }
  .nav b { flex:1; text-align:center; font-size:16px; }
  .stats { display:grid; grid-template-columns:1fr 1fr; gap:7px; color:var(--muted); }
  .stats div { background:var(--surface-subtle); border-radius:8px; padding:6px 10px; }
  .calendar { display:grid; grid-template-columns:repeat(7,minmax(0,1fr)); gap:4px; text-align:center; margin:10px 0; }
  .cell { border-radius:6px; min-height:40px; font-size:12px; padding:3px 0; line-height:16px; overflow-wrap:anywhere; }
  .cell b { display:block; font-size:11px; }
  [data-level="0"] { background:var(--line-subtle); }
  [data-level="1"] { background:#ceeedc; color:#16452e; }
  [data-level="2"] { background:#85d3ab; color:#103d29; }
  [data-level="3"] { background:#237750; color:white; }
  [data-level="4"] { background:#10442e; color:white; }
  .now { outline:2px solid var(--focus); outline-offset:1px; }
  .future { background:transparent; color:var(--muted); opacity:.55; }
  .legend { gap:4px; flex-wrap:wrap; }
  .legend span { border-radius:5px; padding:3px 6px; font-size:11px; }
</style>
