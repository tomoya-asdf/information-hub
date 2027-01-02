<script lang="ts">
  import { Activity, CalendarClock } from '$lib/icons';
  import { api, display, errorMessage, formatDate, type Collection, type Notify, type HubEvent, type QueryResult, type SavedQuery, type Widget } from '$lib/api';
  import { untrack } from 'svelte';
  import { evaluate, literal, type Workspace } from '$lib/designer.svelte';
  import type { Page } from '$lib/api';
  import type { Values } from '$lib/forms';
  import { conditions,visualizations,type Rule } from '$lib/widgets';
  import Visual from './Visual.svelte';
  import BoardGrid from './BoardGrid.svelte';
  import { dayFor } from '$lib/designer.svelte';
  import ChoiceWidget from './ChoiceWidget.svelte';
  import ActivityWidget from './ActivityWidget.svelte';
  import RecordForm from '../RecordForm.svelte';
  import DataTable from '../DataTable.svelte';

  const visualComponents = { chart: () => import('./Chart.svelte'), map: () => import('./Map.svelte') };
  let { designing, workspace, pages, ancestors, widget, event, queries, collections, edit, notify, revision, changed }: { designing:boolean; workspace: Workspace; pages: Page[]; ancestors: string[]; revision: number; changed: () => void; collections: Collection[]; edit: boolean; notify: Notify; widget: Widget; event?: HubEvent; queries: SavedQuery[] } = $props();
  const options = $derived(widget.options ?? {});
  const extra=$derived(conditions(Array.isArray(options.conditions)?options.conditions as Rule[]:[],workspace));
  const input = $derived(workspace.value(widget));
  function array(v: unknown): unknown[] { return Array.isArray(v) ? v : v==null || v==='' ? [] : [v]; }
  const selected = $derived(array(input));
  function select(values: unknown[]) { void workspace.change(widget,widget.type==='list'?values:values[0]); }
  const source = $derived(workspace.widgets.find(w=>w.id===options.filterWidget));
  let computed=$state.raw<Values>({});
  const filter = $derived(array(source ? workspace.value(source) : computed.filterExpression));
  const embedded = $derived(pages.find(p=>p.slug===options.page));
  let lookup=$state<Values>({});
  let formulaError=$state('');
  const locked=$derived(!!computed.readOnlyIf || (!!options.field && workspace.readonly));
  const standalone=$derived(['date','button','checkbox','formula','number','text','subform','form','activity','markdown'].includes(widget.type));
  let host: HTMLDivElement;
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
    const slug=literal(options.lookup);
    if(!slug)return;
    void revision;
    if(event?.collection===slug)void event.id;
    let active=true;
    api<QueryResult>('/query','POST',{collection:slug,sort:[{field:'$updatedAt',desc:true}],limit:1})
      .then(data=>{if(active)lookup=data.records[0]?.data ?? {}})
      .catch(e=>{if(active)problem=errorMessage(e)});
    return ()=>{active=false};
  });
  $effect(()=>{
    if (!result) return;
    const data=rows;
    if (untrack(()=>JSON.stringify(workspace.results.get(widget.id)))!==JSON.stringify(data)) workspace.results.set(widget.id,data);
  });
  const expressions=$derived(Object.fromEntries(['expression','visibleIf','readOnlyIf','highlightIf','filterExpression','paramsExpression'].flatMap(key=>typeof options[key]==='string' ? [[key,String(options[key])]]:[])));
  const bindingInput=$derived.by(()=>{
    if(!Object.keys(expressions).length)return '';
    const ctx=workspace.context({row:rows[0] ?? {},lookup,value:input});
    const src=Object.values(expressions).join(' ');
    return JSON.stringify(Object.fromEntries(Object.entries(ctx).filter(([key])=>new RegExp('\\b'+key+'\\b').test(src))));
  });
  $effect(()=>{
    const data=bindingInput;
    if(!data)return;
    const expr=expressions;
    const clock = Object.values(expr).some(src=>src.includes('hub.today('));
    if (clock) void revision;
    let active=true;
    const timer=setTimeout(()=>evaluate(JSON.parse(data),expr).then(({values})=>{
      if(!active)return;
      formulaError='';
      if(JSON.stringify(computed)!==JSON.stringify(values))computed=values;
      if(widget.type==='formula')workspace.put(widget,values.expression);
    }).catch(err=>{if(active)formulaError=errorMessage(err)}),100);
    return ()=>{active=false;clearTimeout(timer)};
  });
  $effect(()=>{
    const card=host?.closest<HTMLElement>('.widget-card');
    if(card) {
      card.style.visibility=computed.visibleIf===false && !card.closest('.editing')?'hidden':'';
      card.classList.toggle('emphasized',!!computed.highlightIf);
    }
  });
  $effect(() => {
    if(standalone)return;
    if(extra.error){problem=extra.error;result=undefined;return}
    const slug = widget.savedQuery;
    const base = saved?.query ?? widget.query ?? (widget.collection ? { collection: widget.collection, limit: ['combo', 'list'].includes(widget.type) ? 500 : 100 } : undefined);
    const linked = !!(options.filterWidget || options.filterExpression) && typeof options.filterField === 'string';
    if(options.paramsExpression && !computed.paramsExpression || options.filterExpression && !Object.hasOwn(computed,'filterExpression'))return;
    if (!slug && !base) return;
    const condition = options.timezone
      ? {field:options.filterField,op:'dateRange',value:{preset:'day',day:filter[0],timezone:options.timezone}}
      : {field:options.filterField,op:filter.length>1?'in':'eq',value:filter.length>1?filter:filter[0]};
    const filters=[...(base?.filters ?? []),...extra.filters];
    if(linked && (filter.length || options.filterExpression))filters.push(filter.length?condition as NonNullable<import('$lib/api').Query['filters']>[number]:{field:options.filterField as string,op:'in',value:[]});
    const query = base && { ...base, ...(options.paramsExpression ? {params:computed.paramsExpression}:{}),
      ...(filters.length ? {filters}:{}) };
    void revision;
    if (event?.collection === collection || base?.joins?.some(j=>j.collection===event?.collection)) event?.id;
    let active = true;
    loading = true; problem = '';
    if (linked && !options.filterExpression) result = undefined;
    const run=()=> (slug && ((!extra.filters.length && !linked && !options.paramsExpression) || !saved) ? api<QueryResult>(`/queries/${slug}/run`, 'POST') : api<QueryResult>('/query', 'POST', query)).then((value) => { if (active) result = value; })
      .catch((e) => { if (active) problem = errorMessage(e); }).finally(() => { if (active) loading = false; });
    const delay=extra.filters.length?setTimeout(run,150):undefined;
    if(!delay)void run();
    return () => { active = false; clearTimeout(delay); };
  });
</script>

{#snippet renderTable()}<DataTable timestamps={Array.isArray(options.timestamps)?options.timestamps.map(String):[]} timezone={literal(options.zone)||undefined} onSelect={options.onSelect || workspace.target?.slug===collection ? item=>void workspace.select(widget,item):undefined} {rows} {columns} getRecord={(row) => recordsByData.get(row)} />{/snippet}
{#snippet renderMarkdown()}<div class="markdown-body">{@html markdown}</div>{/snippet}
{#snippet renderStat()}<div class="widget-stat"><Activity size={20} /><strong>{options.groupCount ? (rows.length===500?'500+':String(rows.length)) : display(options.value ? rows[0]?.[String(options.value)] : result?.total)}</strong><span>{String(options.unit ?? '件')}</span>
  {#if options.expression}
    {#if options.lookup}<a class="secondary" href={'#collections/'+options.lookup}>{display(computed.expression)}</a>
    {:else}<span class="secondary">{display(computed.expression)}</span>{/if}
  {/if}
</div>{/snippet}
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

<div bind:this={host} class="control-host">
{#if formulaError}<p class="error-box">{formulaError}</p>{/if}
{#if widget.type==='button'}
  <button type="button" class="button button-primary" disabled={designing || locked || workspace.busy || !options.onClick} onclick={()=>workspace.trigger(options.onClick)}>{String(options.label ?? widget.title)}</button>
{:else if widget.type==='text'}
  <input aria-label={widget.title} readonly={locked} value={String(input ?? '')} oninput={e=>workspace.change(widget,e.currentTarget.value)} />
{:else if widget.type==='number'}
  <input type="number" step="any" aria-label={widget.title} readonly={locked} value={input as number} oninput={e=>workspace.change(widget,e.currentTarget.value===''?undefined:e.currentTarget.valueAsNumber)} />
{:else if widget.type==='checkbox'}
  <label class="check-label"><input type="checkbox" disabled={locked} checked={!!input} onchange={e=>workspace.change(widget,e.currentTarget.checked)} />{String(options.label ?? widget.title)}</label>
{:else if widget.type==='formula'}
  <div class="widget-stat"><strong>{display(computed.expression)}</strong>{String(options.unit ?? '')}</div>
{:else if widget.type==='subform'}
  {#if !embedded || ancestors.includes(embedded.slug) || ancestors.length>=4}
    <p class="error-box">参照ページが見つからないか、循環または深さの上限です。</p>
  {:else}
    <BoardGrid {pages} config={embedded.designer ?? {}} {collections} {notify} edit={edit && !locked} parent={workspace}
      ancestors={[...ancestors,embedded.slug]} widgets={embedded.widgets} editing={false} {event} {queries} configure={()=>{}} remove={()=>{}} />
  {/if}
{:else if widget.type === 'date'}
  <div class="day-control">
    <input type="date" disabled={locked} required aria-label={widget.title} value={String(selected[0] ?? '')} onchange={e => select([e.currentTarget.value || dayFor(widget)])} />
    <button disabled={locked} class="button button-outline button-sm" type="button" onclick={() => select([dayFor(widget)])}>今日</button>
  </div>
{:else if widget.type === 'activity'}
  {#key JSON.stringify([widget.type, widget.collection, options])}
    <ActivityWidget collection={widget.collection ?? ''} {options} {revision} {event} />
  {/key}
{:else if widget.type === 'form'}
  {@const target = collections.find(c => c.slug === widget.collection)}
  {#if !target}<p class="error-box">登録先のコレクションがありません</p>
  {:else if !edit}<p class="table-empty">入力には編集権限が必要です。配置の編集中は登録できません。</p>
  {:else}
    {#key target.slug + ':' + target.version}
      <RecordForm collection={target} {workspace} {widget} readonly={locked} saved={() => { changed(); notify(target.name + ' に登録しました'); }} />
    {/key}
  {/if}
{:else if problem}<p class="error-box">{problem}</p>
{:else if widget.type !== 'markdown' && loading && !result}<div class="table-empty">読み込み中…</div>
{:else if widget.type !== 'markdown' && !result}<div class="table-empty">データソースを指定してください</div>
{:else if widget.type === 'combo' || widget.type === 'list'}
  <ChoiceWidget {locked} {widget} {rows} {selected} {select} />
{:else}
  {#if Object.hasOwn(visualizations,widget.type)}
    <Visual {collections} {rows} {options} {lookup} {widget} records={result?.records ?? []} editable={edit && !locked && !widget.savedQuery && !widget.query?.joins?.length && !widget.query?.columns?.length && !widget.query?.metrics?.length && !collection?.startsWith('@')} {notify} {changed} />
  {:else}
  {@const renderer = ({ table: renderTable, chart: renderChart, map: renderMap, timeline: renderTimeline, stat: renderStat, markdown: renderMarkdown } as Partial<Record<Widget['type'],import('svelte').Snippet>>)[widget.type]}
  {#if renderer}{@render renderer()}{/if}
  {/if}
{/if}
</div>
<style>
  .control-host { height: 100%; }
  :global(.widget-card.emphasized) { border-color: var(--accent-ink); background: var(--accent-surface); }
  .day-control { display: flex; align-items: center; gap: 8px; height: 100%; }
  .day-control input { min-width: 0; flex: 1; }
  .widget-stat { flex-wrap: wrap; }
  .secondary { border-left: 1px solid var(--line); padding: 4px 0 4px 12px; font-weight: 650; white-space: nowrap; }
  .secondary:hover { text-decoration: underline; }
</style>
