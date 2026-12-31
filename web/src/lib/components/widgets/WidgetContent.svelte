<script lang="ts">
  import { Activity, CalendarClock } from '$lib/icons';
  import { api, display, errorMessage, formatDate, type Collection, type Notify, type HubEvent, type QueryResult, type SavedQuery, type Widget } from '$lib/api';
  import ActivityWidget from './ActivityWidget.svelte';
  import RecordForm from '../RecordForm.svelte';
  import DataTable from '../DataTable.svelte';

  const visualComponents = { chart: () => import('./Chart.svelte'), map: () => import('./Map.svelte') };
  let { widget, event, queries, collections, edit, notify, revision, changed }: { revision: number; changed: () => void; collections: Collection[]; edit: boolean; notify: Notify; widget: Widget; event?: HubEvent; queries: SavedQuery[] } = $props();
  const options = $derived(widget.options ?? {});
  const saved = $derived(queries.find((q) => q.slug === widget.savedQuery));
  const collection = $derived(saved?.query.collection || widget.query?.collection || widget.collection);
  let result = $state<QueryResult>();
  let loading = $state(false);
  let problem = $state('');
  let markdown = $state('');
  const optionsColumns = $derived(Array.isArray(options.columns) ? options.columns.map(String) : []);
  const rows = $derived(result?.groups.length ? result.groups : (result?.records ?? []).map((r) => r.data));
  const columns = $derived((optionsColumns.length ? optionsColumns : [...new Set(rows.flatMap(Object.keys))].slice(0, 16)).map((id) => ({ id, label: String((options.labels as Record<string,string>)?.[id] ?? id) })));
  const recordsByData = $derived(new Map(result?.records.map((item) => [item.data, item])));

  $effect(() => {
    if (widget.type !== 'markdown') return;
    const source = String(options.markdown ?? '');
    let active = true;
    Promise.all([import('dompurify'), import('marked')]).then(([{ default: DOMPurify }, { marked }]) => {
      if (active) markdown = DOMPurify.sanitize(marked.parse(source, { async: false }), { USE_PROFILES: { html: true }, FORBID_TAGS: ['img', 'style'] });
    }).catch(() => { if (active) problem = 'Markdown を表示できませんでした'; });
    return () => { active = false; };
  });
  $effect(() => {
    const slug = widget.savedQuery;
    const query = widget.query ?? (widget.collection ? { collection: widget.collection, limit: 100 } : undefined);
    if (widget.type === 'activity' || widget.type === 'counter' || widget.type === 'form' || widget.type === 'markdown' || (!slug && !query)) return;
    void revision;
    if (event?.collection === collection) event?.id;
    let active = true;
    loading = true; problem = '';
    (slug ? api<QueryResult>(`/queries/${slug}/run`, 'POST') : api<QueryResult>('/query', 'POST', query)).then((value) => { if (active) result = value; })
      .catch((e) => { if (active) problem = errorMessage(e); }).finally(() => { if (active) loading = false; });
    return () => { active = false; };
  });
</script>

{#snippet renderTable()}<DataTable {rows} {columns} getRecord={(row) => recordsByData.get(row)} />{/snippet}
{#snippet renderMarkdown()}<div class="markdown-body">{@html markdown}</div>{/snippet}
{#snippet renderStat()}<div class="widget-stat"><Activity size={20} /><strong>{display(options.value ? rows[0]?.[String(options.value)] : result?.total)}</strong><span>{String(options.unit ?? '件')}</span></div>{/snippet}
{#snippet renderVisual(type: keyof typeof visualComponents)}
  {#if rows.length === 0}<div class="table-empty">データがありません</div>
  {:else}{#await visualComponents[type]()}<div class="table-empty">読み込み中…</div>{:then module}<module.default {rows} {options} />{:catch}<p class="error-box">表示コンポーネントを読み込めませんでした</p>{/await}{/if}
{/snippet}
{#snippet renderChart()}{@render renderVisual('chart')}{/snippet}
{#snippet renderMap()}{@render renderVisual('map')}{/snippet}
{#snippet renderTimeline()}
  {#if rows.length === 0}<div class="table-empty">イベントがありません</div>{:else}
    <ol class="timeline">{#each rows as row}{@const time = row[String(options.date ?? 'timestamp')]}
      <li><CalendarClock size={15} /><div><strong>{display(row[String(options.label ?? 'title')])}</strong><time>{typeof time === 'string' && !Number.isNaN(Date.parse(time)) ? formatDate(time) : display(time)}</time></div></li>
    {/each}</ol>
  {/if}
{/snippet}

{#if widget.type === 'activity' || widget.type === 'counter'}
  {#key JSON.stringify([widget.type, widget.collection, options])}
    <ActivityWidget collection={widget.collection ?? ''} counter={widget.type === 'counter'} {options} {edit} {changed} {revision} {event} />
  {/key}
{:else if widget.type === 'form'}
  {@const target = collections.find(c => c.slug === widget.collection)}
  {#if !target}<p class="error-box">登録先のコレクションがありません</p>
  {:else if !edit}<p class="table-empty">入力には編集権限が必要です。配置の編集中は登録できません。</p>
  {:else}
    {#key target.slug + ':' + target.version}
      <RecordForm collection={target} saved={() => { changed(); notify(target.name + ' に登録しました'); }} />
    {/key}
  {/if}
{:else if problem}<p class="error-box">{problem}</p>
{:else if widget.type !== 'markdown' && loading && !result}<div class="table-empty">読み込み中…</div>
{:else if widget.type !== 'markdown' && !result}<div class="table-empty">データソースを指定してください</div>
{:else}
  {@const renderer = { table: renderTable, chart: renderChart, map: renderMap, timeline: renderTimeline, stat: renderStat, markdown: renderMarkdown }[widget.type]}
  {@render renderer()}
{/if}
