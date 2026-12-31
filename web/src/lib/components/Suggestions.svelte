<script lang="ts">
  import { api, errorMessage, type QueryResult } from '$lib/api';
  import { sources, type Field, type Source, type Values } from '$lib/forms';
  import Button from './ui/button/button.svelte';

  let { field, collection, value, choose }: {
    field: Field; collection: string; value: unknown; choose: (source: Source, row: Values) => void;
  } = $props();
  let opened = $state(false);
  let busy = $state(false);
  let problem = $state('');
  let items = $state<{source: Source; row: Values; title: string}[]>([]);
  const term = $derived(String(value ?? '').trim());
  $effect(() => {
    if (!opened) return;
    const keyword = term, slug = collection, config = field;
    let active = true;
    busy = true; items = []; problem = '';
    const timer = setTimeout(async () => {
      try {
        const lists = await Promise.allSettled(sources(config).map(async source => {
          const result = await api<QueryResult>('/query','POST',{
            collection: source.collection ?? slug, limit: 100,
            filters: [{field: source.field, op: 'contains', value: keyword}],
            sort: [{field:'$updatedAt',desc:true}]
          });
          const seen = new Set<string>();
          return result.records.flatMap(({data: row}) => {
            const name = row[source.field];
            if (typeof name !== 'string' || !name.trim() || seen.has(name)) return [];
            seen.add(name);
            const detail = source.detail.map(k => row[k]).filter(v => v != null && v !== '').join(' · ');
            return [{source, row, title: name + (detail ? ' ｜ ' + detail : '')}];
          }).slice(0,10);
        }));
        if (!active) return;
        items = lists.flatMap(r => r.status === 'fulfilled' ? r.value : []);
        problem = lists.flatMap(r => r.status === 'rejected' ? [errorMessage(r.reason)] : []).join(' ');
      } catch (e) { if (active) problem = errorMessage(e); }
      finally { if (active) busy = false; }
    }, 250);
    return () => { active = false; clearTimeout(timer); };
  });
</script>

<Button size="sm" variant="outline" aria-expanded={opened} onclick={() => opened = !opened}>
  {opened ? '候補を閉じる' : '履歴・候補から入力'}
</Button>
{#if opened}
  <div class="choices">
    <small>入力欄で絞り込み。選択すると関連項目も置き換わります。</small>
    {#if problem}<p role="alert">{problem}</p>{/if}
    {#if busy}検索中…
    {:else}
      {#each items as item}
        <button type="button" onclick={() => { choose(item.source, item.row); opened = false; }}>
          <small>{item.source.label ?? item.source.collection ?? '履歴'}</small> {item.title}
        </button>
      {:else}候補がありません。直接入力できます。{/each}
    {/if}
  </div>
{/if}

<style>
  .choices { max-height: 15rem; overflow:auto; background:var(--surface-subtle); padding:8px; border-radius:8px }
  button { display:block; width:100%; text-align:left; padding:9px 4px; border-bottom:1px solid var(--line); overflow-wrap:anywhere }
  button:hover,button:focus { background:var(--accent-surface) }
  small { color:var(--green) }
</style>
