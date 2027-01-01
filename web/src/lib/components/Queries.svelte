<script lang="ts">
  import SortableList from './SortableList.svelte';
  import { Code2, Pencil, Play, Plus, Trash2 } from '$lib/icons';
  import { api, errorMessage, parseObject, type Collection, type Notify, type QueryResult, type SavedQuery } from '$lib/api';
  import { slugSchema } from '$lib/validation';
  import Button from './ui/button/button.svelte';
  import DataTable from './DataTable.svelte';
  import JsonDialog from './JsonDialog.svelte';
  import Dialog from './Dialog.svelte';

  let { queries, collections, edit, changed, notify }: { queries: SavedQuery[]; collections: Collection[]; edit: boolean; changed: () => Promise<void>; notify: Notify } = $props();
  let current = $state<SavedQuery>();
  let result = $state<QueryResult>();
  let error = $state('');
  let busy = $state(false);
  let modal = $state('');
  let selected = $state<SavedQuery>();
  const rows = $derived(result?.groups.length ? result.groups : result?.records.map((r) => ({ ...r.data, $id: r.id })) ?? []);
  const columns = $derived([...new Set(rows.flatMap(Object.keys))].map((id) => ({ id, label: id })));
  const recordsByID = $derived(new Map(result?.records.map((item) => [item.id, item])));

  async function run(q: SavedQuery) {
    busy = true; error = ''; current = q;
    try { result = await api(`/queries/${q.slug}/run`, 'POST'); } catch (e) { result = undefined; error = errorMessage(e); } finally { busy = false; }
  }
  async function save(raw: string) {
    const value = parseObject(raw);
    const slug = slugSchema.parse(value.slug);
    if (selected && slug !== selected.slug) throw new Error('識別子を変更する場合は、新しいクエリとして保存してください。');
    await api(`/queries/${slug}`, 'PUT', value); await changed(); notify('クエリを保存しました');
  }
  async function remove() {
    if (!selected) return;
    busy = true;
    try { await api(`/queries/${selected.slug}`, 'DELETE'); if (current?.slug === selected.slug) { current = undefined; result = undefined; } await changed(); notify('クエリを削除しました'); modal = ''; }
    catch (e) { error = errorMessage(e); modal = ''; } finally { busy = false; }
  }
</script>

<div class="page-heading"><div><p class="breadcrumb">データ管理</p><h1>保存済みクエリ</h1><p>フィルター、ソート、集計を保存し、ダッシュボードから再利用できます。</p></div>{#if edit}<Button onclick={() => { selected = undefined; modal = 'edit'; }}><Plus size={16} />クエリを作成</Button>{/if}</div>
{#if error}<p class="error-box" role="alert">{error}</p>{/if}
<section class="panel">
  {#if !queries.length}<div class="empty-state"><span class="feature-icon"><Code2 size={23} /></span><h2>保存済みクエリがありません</h2><p>コレクションを絞り込むクエリを作成できます。</p></div>{/if}
  <SortableList items={queries} kind="queries" {edit} {changed} {notify}>{#snippet children(q)}
    <div class="list-row"><span class="icon-tile"><Code2 size={18} /></span><div class="row-main"><strong>{q.name}</strong><small>{q.query.collection} · {q.slug}</small></div>
      <Button variant="outline" size="sm" disabled={busy} onclick={() => run(q)}><Play size={14} />実行</Button>
      {#if edit}<Button variant="ghost" size="icon" aria-label="クエリを編集" onclick={() => { selected = q; modal = 'edit'; }}><Pencil size={16} /></Button><Button variant="ghost" size="icon" aria-label="クエリを削除" onclick={() => { selected = q; modal = 'delete'; }}><Trash2 size={16} /></Button>{/if}
    </div>
  {/snippet}</SortableList>
</section>
{#if result && current}<section class="panel result-panel"><div class="panel-header"><div><h2>{current.name}</h2><p>{result.total} 件のレコードに一致</p></div></div>
  {#key current.slug}<DataTable {rows} {columns} getRecord={result.groups.length ? undefined : (row) => recordsByID.get(String(row.$id))} />{/key}
</section>{/if}
{#if modal === 'edit'}<JsonDialog title={selected ? 'クエリを編集' : 'クエリを作成'} initial={selected ?? { slug: '', name: '', query: { collection: collections[0]?.slug ?? '', filters: [], sort: [{ field: '$updatedAt', desc: true }] } }} close={() => modal = ''} submit={save} />
{:else if modal === 'delete'}<Dialog title="クエリを削除" close={() => modal = ''}><p>「{selected?.name}」を削除します。</p><div class="dialog-actions"><Button variant="outline" onclick={() => modal = ''}>キャンセル</Button><Button variant="danger" onclick={remove} disabled={busy}>削除</Button></div></Dialog>{/if}
