<script lang="ts" generics="T extends { slug: string; name: string }">
  import type { Snippet } from 'svelte';
  import { api, errorMessage, type Notify } from '$lib/api';
  import { Grip } from '$lib/icons';

  let { items, kind, edit, changed, notify, children }: {
    items: T[]; kind: 'collections' | 'pages' | 'queries'; edit: boolean;
    changed: () => Promise<void>; notify: Notify; children: Snippet<[T]>;
  } = $props();
  let source = $state('');
  let target = $state('');
  let busy = $state(false);

  async function move(slug: string, index: number) {
    const slugs = items.map(item => item.slug);
    const from = slugs.indexOf(slug);
    if (busy || from < 0 || index < 0 || index >= items.length || from === index) return;
    slugs.splice(from, 1);
    slugs.splice(index, 0, slug);
    busy = true;
    try {
      await api('/order/' + kind, 'PUT', { slugs });
      await changed();
      notify('並び順を保存しました');
    } catch (e) { notify(errorMessage(e)); }
    finally { busy = false; }
  }

  function under(e: PointerEvent) {
    return document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-sort-item]')?.dataset.sortItem ?? '';
  }
  function reset() { source = target = ''; }
</script>

{#each items as item, i (item.slug)}
  <div data-sort-item={item.slug} class:card={kind === 'pages'} class:dragging={source === item.slug} class:drop={target === item.slug && target !== source}>
    {#if edit && items.length > 1}
      <button type="button" class="grip" aria-label={item.name + ' の並び替え'} title="ドラッグまたは矢印キーで並び替え" aria-disabled={busy}
        onpointerdown={e => {
          if (busy || !e.isPrimary || e.button !== 0) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          source = item.slug;
        }}
        onpointermove={e => {
          if (source !== item.slug) return;
          if (e.clientY < 65 || e.clientY > innerHeight - 50) window.scrollBy(0, e.clientY < 65 ? -24 : 24);
          target = under(e);
        }}
        onpointerup={e => {
          if (source === item.slug) void move(source, items.findIndex(value => value.slug === under(e)));
          reset();
        }}
        onlostpointercapture={reset} onpointercancel={reset}
        onkeydown={e => {
          if (e.key === 'Escape') reset();
          if (!['ArrowUp','ArrowDown','ArrowLeft','ArrowRight'].includes(e.key)) return;
          e.preventDefault();
          void move(item.slug, i + (['ArrowUp','ArrowLeft'].includes(e.key) ? -1 : 1));
        }}><Grip size={17} /></button>
    {/if}
    {@render children(item)}
  </div>
{/each}

<style>
  [data-sort-item] { display: flex; align-items: center; min-width: 0; position: relative; }
  [data-sort-item] > :global(.list-row), [data-sort-item] > :global(.template-card) { flex: 1; min-width: 0; }
  [data-sort-item]:not(.card):not(:last-child) { border-bottom: 1px solid var(--line-subtle); }
  .grip { cursor: grab; touch-action: none; color: var(--muted); padding: 10px 6px; margin-left: 6px; border-radius: 6px; }
  .grip:hover, .grip:focus-visible { color: var(--accent-ink); background: var(--surface-subtle); }
  .card { align-items: stretch; }
  .card .grip { position: absolute; top: 10px; right: 10px; }
  .dragging { opacity: .55; }
  .dragging .grip { cursor: grabbing; }
  .drop { outline: 2px solid var(--focus); outline-offset: -2px; border-radius: 8px; }
</style>
