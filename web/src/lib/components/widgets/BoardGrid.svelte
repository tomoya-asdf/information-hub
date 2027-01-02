<script lang="ts">
  import { Workspace, type Designer } from '$lib/designer.svelte';
  import { onMount, untrack }  from 'svelte';
  import type { GridStack, GridStackWidget } from 'gridstack';
  import 'gridstack/dist/gridstack.min.css';
  import { Grip, Pencil, X } from '$lib/icons';
  import type { Page, Collection, Notify, HubEvent, SavedQuery, Widget } from '$lib/api';
  import Button from '../ui/button/button.svelte';
  import Layout from './Layout.svelte';
  import {childIDs,isLayout} from '$lib/widgets';
  import WidgetContent from './WidgetContent.svelte';

  let { pages, config, parent, ancestors, collections, edit, notify, widgets, editing, event, queries, configure, remove }: {
    pages: Page[]; config: Designer; parent?: Workspace; ancestors: string[];
    collections: Collection[]; edit: boolean; notify: Notify; widgets: Widget[]; editing: boolean; event?: HubEvent; queries: SavedQuery[];
    configure: (id: string) => void; remove: (id: string) => void;
  } = $props();
  const items=$derived.by(()=>{
    if(editing)return widgets;
    const nested=new Set(widgets.flatMap(childIDs));
    return widgets.filter(w=>!nested.has(w.id));
  });
  const workspace = untrack(() => new Workspace(config, widgets, collections, pages, edit && !editing, notify, parent));
  $effect(() => { workspace.edit=edit && !editing; workspace.collections=collections; workspace.pages=pages; workspace.widgets=widgets; workspace.config=config; });
  $effect(() => {
    if (!widgets.some(w => JSON.stringify(w.options ?? {}).includes('hub.today('))) return;
    // Recheck date expressions at local midnight in time zones with 15 minute offsets.
    let previous = Math.floor(Date.now()/900000);
    const timer = setInterval(() => {
      const now = Math.floor(Date.now()/900000);
      if (now !== previous) { previous = now; workspace.revision++; }
    }, 30000);
    return () => clearInterval(timer);
  });
  export function pending() { return workspace.dirty; }
  function unload(e: BeforeUnloadEvent) { if (workspace.dirty) e.preventDefault(); }
  let container: HTMLDivElement;
  let grid = $state.raw<GridStack>();
  let gridError = $state(false);
  onMount(() => {
    if (!editing) void workspace.trigger(config.onLoad);
    let active = true;
    let instance: GridStack;
    import('gridstack').then(({ GridStack }) => {
      if (!active) return;
      instance = GridStack.init({ column: 12, cellHeight: 66, margin: 8, handle: '.widget-handle', float: true }, container);
      grid = instance;
    }).catch(() => { if (active) gridError = true; });
    return () => { active = false; instance?.destroy(false); };
  });
  $effect(() => { if (editing) grid?.enable(); else grid?.disable(); });

  export function snapshot() {
    const positions = new Map((grid?.save(false) as GridStackWidget[] | undefined)?.map((item) => [item.id, item]));
    return widgets.map((w) => {
      const p = positions.get(w.id);
      return p ? { ...w, x: p.x ?? w.x, y: p.y ?? w.y, w: p.w ?? w.w, h: p.h ?? w.h } : { ...w };
    });
  }
</script>

{#snippet content(widget:Widget)}
  {#if isLayout(widget)}
    {@const nested=childIDs(widget).flatMap(id=>widgets.filter(w=>w.id===id))}
    {#if editing}
      <p>{nested.map(w=>w.title).join(' · ') || '配置するウィジェットを選択してください'}</p>
    {:else}
      <Layout {widget} items={nested} {content}/>
    {/if}
  {:else}
    <WidgetContent designing={editing} {workspace} {pages} {ancestors} revision={workspace.revision} changed={() => workspace.revision++} {collections} edit={edit && !editing} {notify} {widget} {event} {queries} />
  {/if}
{/snippet}
<svelte:window onbeforeunload={unload} />
{#if workspace.dirty}<small class="count-badge">未保存の変更があります</small>{/if}
{#if gridError}<p class="error-box" role="alert">グリッドを読み込めませんでした。</p>{/if}
<div class="grid-stack" class:editing bind:this={container}>
  {#each items as widget (widget.id)}
    <div class="grid-stack-item" {...{ 'gs-id': widget.id, 'gs-x': widget.x, 'gs-y': widget.y, 'gs-w': widget.w, 'gs-h': widget.h, 'gs-min-w': 2, 'gs-min-h': 2, 'gs-max-h': 30 }}>
      <div class="grid-stack-item-content widget-card" data-type={widget.type}>
        <header class="widget-header" class:widget-handle={editing}>
          <h3>{#if editing}<Grip size={16} />{/if}{widget.title}</h3>
          {#if editing}<div class="inline"><Button size="icon" variant="ghost" aria-label={`${widget.title} の設定`} onclick={() => configure(widget.id)}><Pencil size={15} /></Button><Button size="icon" variant="ghost" aria-label={`${widget.title} を取り除く`} onclick={() => remove(widget.id)}><X size={15} /></Button></div>{/if}
        </header>
        <div class="widget-content">{@render content(widget)}</div>
      </div>
    </div>
  {/each}
</div>
