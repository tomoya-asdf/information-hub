<script lang="ts">
  import { onMount } from 'svelte';
  import { errorMessage, type HubEvent } from '$lib/api';
  import { localDay, adjust, totals, summary, shiftMonth } from '$lib/activity';

  let {collection, counter, options, edit, revision, changed, event}: {
    collection: string; counter: boolean; options: Record<string, unknown>; edit: boolean;
    revision: number; changed: () => void; event?: HubEvent
  } = $props();
  const date = $derived(String(options.dayField ?? 'day'));
  const field = $derived(String(options.countField ?? 'times'));
  let today = $state(localDay());
  let selected = $state('');
  const current = $derived(today.slice(0,7));
  const month = $derived(selected || current);
  let counts = $state.raw(new Map<string,number>());
  let loading = $state(true);
  let saving = $state(false);
  let failure = $state('');
  let warning = $state('');
  let refresh = $state(0);
  const stats = $derived(summary(counts, today, month));
  const count = $derived(counts.get(today) ?? 0);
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
    totals(collection, date, field, today, counter, () => cancelled)
      .then(value => { if (!cancelled) { counts = value; failure = ''; } })
      .catch(e => { if (!cancelled) failure = errorMessage(e); })
      .finally(() => { if (!cancelled) loading = false; });
    return () => { cancelled = true; };
  });
  async function change(delta: 1 | -1) {
    if (saving || loading || !edit || failure || (delta < 0 && !count)) return;
    if (today !== localDay()) { today = localDay(); warning = '日付が変わりました。再度操作してください。'; return; }
    saving = true; warning = '';
    try { await adjust(collection, date, field, today, delta); }
    catch (e) { warning = errorMessage(e); }
    finally { changed(); saving = false; }
  }
  function move(by: number) {
    const next = shiftMonth(month, by);
    selected = next === current ? '' : next;
  }
</script>

<div class="activity-widget" aria-busy={loading || saving}>
  {#if failure}
    <p class="error-box" role="alert">{failure}</p><button onclick={() => refresh++}>再読み込み</button>
  {:else if counter}
    <div class="counter">
      <button disabled={!edit || loading || saving || !count} onclick={() => change(-1)}>−1</button>
      <div aria-live="polite"><small>{today}</small><strong>{loading && !count ? '…' : count} 回</strong></div>
      <button class="plus" disabled={!edit || loading || saving} onclick={() => change(1)}>＋1</button>
    </div>
    {#if warning}<p class="error-box" role="alert">{warning}</p>{/if}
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
  .counter,.nav,.legend { display:flex; justify-content:center; align-items:center; gap:10px; }
  .counter { text-align:center; gap:clamp(10px,4vw,40px); }
  strong,small { display:block; }
  strong { font-size:20px; color:var(--ink); line-height:1.4; }
  .counter strong { font-size:28px; }
  button { border:1px solid var(--line-control); background:var(--surface); border-radius:10px; min-width:36px; min-height:34px; padding:4px 8px; cursor:pointer; }
  button:disabled { opacity:.45; cursor:default; }
  .counter button { font-size:21px; font-weight:600; min-width:56px; min-height:48px; }
  .plus { background:var(--primary); color:white; }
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
