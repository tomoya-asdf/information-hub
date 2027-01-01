<script lang="ts">
  import { SvelteMap } from 'svelte/reactivity';
  import { localDay } from '$lib/activity';
  import { onMount } from 'svelte';
  import type { GridStack, GridStackWidget } from 'gridstack';
  import 'gridstack/dist/gridstack.min.css';
  import { Grip, Pencil, X } from '$lib/icons';
  import type { Collection, Notify, HubEvent, SavedQuery, Widget } from '$lib/api';
  import Button from '../ui/button/button.svelte';
  import WidgetContent from './WidgetContent.svelte';

  let { collections, edit, notify, widgets, editing, event, queries, configure, remove }: {
    collections: Collection[]; edit: boolean; notify: Notify; widgets: Widget[]; editing: boolean; event?: HubEvent; queries: SavedQuery[];
    configure: (id: string) => void; remove: (id: string) => void;
  } = $props();
  const selections = new SvelteMap<string, unknown[]>();
  const today = localDay();
  function selection(id: string) {
    return selections.get(id) ?? (widgets.some(w => w.id === id && w.type === 'date') ? [today] : []);
  }
  let revision = $state(0);
  let container: HTMLDivElement;
  let grid = $state.raw<GridStack>();
  let gridError = $state(false);
  onMount(() => {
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

{#if gridError}<p class="error-box" role="alert">グリッドを読み込めませんでした。</p>{/if}
<div class="grid-stack" class:editing bind:this={container}>
  {#each widgets as widget (widget.id)}
    <div class="grid-stack-item" {...{ 'gs-id': widget.id, 'gs-x': widget.x, 'gs-y': widget.y, 'gs-w': widget.w, 'gs-h': widget.h, 'gs-min-w': 2, 'gs-min-h': 2, 'gs-max-h': 30 }}>
      <div class="grid-stack-item-content widget-card">
        <header class="widget-header" class:widget-handle={editing}>
          <h3>{#if editing}<Grip size={16} />{/if}{widget.title}</h3>
          {#if editing}<div class="inline"><Button size="icon" variant="ghost" aria-label={`${widget.title} の設定`} onclick={() => configure(widget.id)}><Pencil size={15} /></Button><Button size="icon" variant="ghost" aria-label={`${widget.title} を取り除く`} onclick={() => remove(widget.id)}><X size={15} /></Button></div>{/if}
        </header>
        <div class="widget-content"><WidgetContent selected={selection(widget.id)} select={values => selections.set(widget.id, values)}
          filter={selection(String(widget.options?.filterWidget ?? ''))} {revision} changed={() => revision++} {collections} edit={edit && !editing} {notify} {widget} {event} {queries} /></div>
      </div>
    </div>
  {/each}
</div>
