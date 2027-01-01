<script lang="ts">
  import { ChevronLeft, ChevronRight, Code2, Copy, History, Pencil, Plus, Search, Trash2 } from '$lib/icons';
  import { api, errorMessage, formatDate, parseObject, pretty, type Collection, type DeduplicationResult, type HubEvent, type Notify, type Query, type QueryResult, type RecordItem, type Version } from '$lib/api';
  import Button from './ui/button/button.svelte';
  import DataTable from './DataTable.svelte';
  import Dialog from './Dialog.svelte';
  import JsonDialog from './JsonDialog.svelte';
  import Relations from './Relations.svelte';
  import CollectionEditor from './CollectionEditor.svelte';
  import RecordEditor from './RecordEditor.svelte';
  import RecordDetails from './RecordDetails.svelte';

  let { collections, collection, edit, event, recordID, changed, notify }: {
    collections: Collection[]; collection: Collection; edit: boolean; event?: HubEvent; recordID?: string; changed: () => Promise<void>; notify: Notify;
  } = $props();
  const limit = 50;
  let offset = $state(0);
  let text = $state('');
  let search = $state('');
  let query = $state<Partial<Query>>({});
  let result = $state<QueryResult>({ records: [], groups: [], total: 0 });
  let loading = $state(true);
  let error = $state('');
  let reload = $state(0);
  let selected = $state<string[]>([]);
  let record = $state<RecordItem>();
  let modal = $state('');
  let versions = $state<Version[]>([]);
  let busy = $state(false);
  let deduplicateFields = $state<string[]>([]);
  let keep = $state('oldest');
  let deduplication = $state<DeduplicationResult>();
  let deduplicateError = $state('');
  const properties = $derived((collection.schema.properties ?? {}) as Record<string, { title?: string }>);
  const rowFields = $derived(Object.entries(properties).map(([id, v]) => ({ id, label: v?.title || id })));
  const groupFields = $derived([...(query.groupBy ?? []), ...(query.metrics ?? []).map((m) => m.as)].map((id) => ({ id, label: id })));
  const tableRows = $derived(query.metrics?.length ? result.groups : result.records.map((r) => ({ ...r.data, $id: r.id, $updatedAt: formatDate(r.updatedAt) })));
  const columns = $derived(query.metrics?.length ? groupFields : [{ id: '$id', label: 'レコード ID' }, ...rowFields, { id: '$updatedAt', label: '更新日時' }]);
  const recordsByID = $derived(new Map(result.records.map((item) => [item.id, item])));

  $effect(() => {
    const input = { ...query, collection: collection.slug, text, limit, offset };
    reload;
    if (event?.collection === collection.slug) event.id;
    let active = true;
    loading = true; error = '';
    api<QueryResult>('/query', 'POST', input).then((v) => {
      if (active) { result = v; if (!input.metrics?.length && input.offset >= v.total && input.offset > 0) offset = Math.max(0, input.offset - limit); }
    }).catch((e) => { if (active) error = errorMessage(e); }).finally(() => { if (active) loading = false; });
    return () => { active = false; };
  });

  $effect(() => {
    if (!recordID) return;
    let active = true;
    api<RecordItem>(`/collections/${collection.slug}/records/${encodeURIComponent(recordID)}`).then((item) => {
      if (active) { record = item; modal = 'view-record'; }
    }).catch((e) => { if (active) error = errorMessage(e); });
    return () => { active = false; };
  });

  function closeRecord() { modal = ''; if (recordID) window.location.hash = `collections/${collection.slug}`; }

  async function history() { try { versions = await api(`/collections/${collection.slug}/versions`); modal = 'history'; } catch (e) { error = errorMessage(e); } }
  async function refreshed(message: string) { reload++; selected = []; await changed(); notify(message); }
  function toggle(id: string, checked: boolean) { selected = checked ? [...new Set([...selected, id])] : selected.filter((item) => item !== id); }
  function openDeduplication() { deduplicateFields = []; keep = 'oldest'; deduplication = undefined; deduplicateError = ''; modal = 'deduplicate'; }
  async function deduplicate(apply: boolean) {
    busy = true; deduplicateError = '';
    try {
      deduplication = await api<DeduplicationResult>(`/collections/${collection.slug}/deduplicate`, 'POST', { fields: deduplicateFields, keep, apply });
      if (apply) { await refreshed(`${deduplication.deleted} 件の重複レコードを削除しました`); if (deduplication.deleted === deduplication.matches) modal = ''; }
    } catch (e) { deduplicateError = errorMessage(e); } finally { busy = false; }
  }
  async function remove() {
    busy = true;
    try {
      if (modal === 'delete-collection') { await api(`/collections/${collection.slug}`, 'DELETE'); window.location.hash = 'collections'; await changed(); notify('コレクションを削除しました'); }
      else {
        const ids = record ? [record.id] : selected;
        const revisions = new Map(result.records.map((r) => [r.id, r.revision]));
        await api(`/collections/${collection.slug}/batch`, 'POST', { operations: ids.map((id) => ({ action: 'delete', id, revision: revisions.get(id) })) });
        await refreshed('レコードを削除しました');
      }
      modal = '';
    } catch (e) { error = errorMessage(e); modal = ''; } finally { busy = false; }
  }
</script>

<div class="page-heading"><div><p class="breadcrumb"><a href="#collections">コレクション</a><span>/</span>{collection.name}</p><h1>{collection.name}</h1><p>{collection.description || collection.slug}</p></div>
  <div class="heading-actions"><Button variant="outline" onclick={()=>modal='relations'}>リレーション</Button><Button variant="outline" onclick={history}><History size={16} />履歴</Button>{#if edit}<Button variant="outline" onclick={() => modal = 'schema'}><Code2 size={16} />スキーマ</Button><Button onclick={() => { record = undefined; modal = 'record'; }}><Plus size={16} />レコードを追加</Button>{/if}</div>
</div>
<section class="panel">
  <div class="panel-header"><div><h2>レコード <span class="count-badge">{result.total}</span></h2><p>スキーマ v{collection.version} · {collection.slug}</p></div></div>
  <div class="table-tools">
    <form class="search-form" onsubmit={(e) => { e.preventDefault(); offset = 0; text = search.trim(); selected = []; }}><label class="search-field"><Search size={16} /><input type="search" aria-label="レコードを検索" placeholder="レコードを検索" bind:value={search} /></label><Button variant="outline" type="submit">検索</Button></form>
    <Button variant="outline" onclick={() => modal = 'filter'}><Code2 size={15} />フィルター・集計</Button>
    {#if edit && selected.length}<Button variant="danger" onclick={() => { record = undefined; modal = 'delete-record'; }}><Trash2 size={15} />{selected.length}件を削除</Button>{/if}
    {#if edit}<Button variant="ghost" onclick={() => modal = 'batch'}>一括操作</Button><Button variant="ghost" onclick={openDeduplication}>重複排除</Button>{/if}
  </div>
  {#if error}<p class="error-box in-panel" role="alert">{error}</p>{/if}
  {#if loading && tableRows.length === 0}<div class="table-empty">読み込み中…</div>
  {:else}<DataTable {collections} rows={tableRows} {columns} rowActions={edit && !query.metrics?.length ? actions : undefined}
    getRecord={query.metrics?.length ? undefined : (row) => recordsByID.get(String(row.$id))} />{/if}
  <div class="table-footer"><span>{query.metrics?.length ? `${result.total} レコードを集計` : `${result.total ? offset + 1 : 0}–${offset + result.records.length} / ${result.total} 件`}</span>
    <div class="inline"><Button variant="outline" size="icon" aria-label="前のページ" disabled={offset === 0} onclick={() => { offset -= limit; selected = []; }}><ChevronLeft size={16} /></Button>
      <Button variant="outline" size="icon" aria-label="次のページ" disabled={query.metrics?.length ? result.groups.length < limit : offset + limit >= result.total} onclick={() => { offset += limit; selected = []; }}><ChevronRight size={16} /></Button></div></div>
</section>
{#if edit}<div class="collection-delete"><Button variant="ghost" onclick={() => modal = 'delete-collection'}><Trash2 size={15} />コレクションを削除</Button></div>{/if}

{#if modal==='relations'}<Relations {collections} {collection} {edit} close={()=>modal=''} saved={()=>refreshed('関連を保存しました')}/>{/if}

{#snippet actions(row: Record<string, unknown>)}
  {@const item = recordsByID.get(String(row.$id))!}
  <div class="inline"><input type="checkbox" aria-label={`${item.id} を選択`} checked={selected.includes(item.id)} onchange={(e) => toggle(item.id, e.currentTarget.checked)} />
    <Button variant="ghost" size="icon" aria-label="レコードを編集" onclick={() => { record = item; modal = 'record'; }}><Pencil size={15} /></Button>
    <Button variant="ghost" size="icon" aria-label="レコードをコピー" title="レコードをコピー" onclick={() => { record = item; modal = 'copy'; }}><Copy size={15} /></Button>
    <Button variant="ghost" size="icon" aria-label="レコードを削除" onclick={() => { record = item; modal = 'delete-record'; }}><Trash2 size={15} /></Button></div>
{/snippet}

{#if modal === 'schema'}<CollectionEditor existing={collection} close={() => modal = ''} saved={() => refreshed('スキーマを保存しました')} />
{:else if modal === 'copy' && record}<RecordEditor {collection} copy={record.data} close={closeRecord} saved={() => refreshed('レコードをコピーしました')} />
{:else if modal === 'record'}<RecordEditor {collection} {record} close={closeRecord} saved={() => refreshed('レコードを保存しました')} />
{:else if modal === 'view-record' && record}<RecordDetails {collections} collection={collection.slug} data={record.data} recordID={record.id} close={closeRecord} />
{:else if modal === 'batch'}<JsonDialog title="レコードの一括操作" description="create、update、upsert、delete を 1 回で実行できます。" label="実行" initial={{ operations: [{ action: 'create', data: {} }] }} close={() => modal = ''} submit={async (raw) => { await api(`/collections/${collection.slug}/batch`, 'POST', parseObject(raw)); await refreshed('一括操作が完了しました'); }} />
{:else if modal === 'deduplicate'}<Dialog title="重複レコードの整理" description="同じ値を持つレコードをまとめ、指定した条件で 1 件を残します。" close={() => modal = ''}>
  <form class="form-stack" onsubmit={(e) => { e.preventDefault(); void deduplicate(false); }}>
    <fieldset><legend>重複を判定するフィールド</legend>{#each rowFields as field (field.id)}<label class="check-label"><input type="checkbox" value={field.id} bind:group={deduplicateFields} onchange={() => deduplication = undefined} />{field.label}</label>{:else}<p>フィールドをスキーマに定義してください。</p>{/each}</fieldset>
    <label>残すレコード<select bind:value={keep} onchange={() => deduplication = undefined}><option value="oldest">作成日時が古いレコード</option><option value="newest">作成日時が新しいレコード</option></select></label>
    {#if deduplication}<p>{deduplication.matches} 件の重複レコードが見つかりました。{deduplication.matches > 500 ? '一度に最大500件を削除できます。' : ''}</p>{/if}
    {#if deduplicateError}<p class="error-box" role="alert">{deduplicateError}</p>{/if}
    <div class="dialog-actions"><Button variant="outline" type="submit" disabled={busy || !deduplicateFields.length}>プレビュー</Button>
      {#if deduplication && deduplication.matches > 0 && deduplication.deleted === 0}<Button variant="danger" disabled={busy} onclick={() => deduplicate(true)}>{deduplication.records.length} 件を削除</Button>{/if}</div>
  </form>
</Dialog>
{:else if modal === 'filter'}<JsonDialog title="フィルター・集計" description="filters、sort、groupBy、metrics を指定します。" label="適用" initial={{ filters: [], sort: [], ...query }} close={() => modal = ''} submit={async (raw) => {
  const next = parseObject(raw) as Partial<Query>; await api('/query', 'POST', { ...next, collection: collection.slug, text, limit, offset: 0 }); query = next; offset = 0; selected = [];
}} />
{:else if modal === 'history'}<Dialog title="スキーマ履歴" close={() => modal = ''} wide>
  {#each versions as version (version.version)}<details class="history-entry" open={version.version === collection.version}><summary>v{version.version} · {formatDate(version.createdAt)}</summary><pre>{pretty(version.schema)}</pre>{#if version.unique?.length || version.relations?.length}<pre>{pretty({ unique: version.unique, relations: version.relations })}</pre>{/if}</details>{/each}
</Dialog>
{:else if modal.startsWith('delete-')}<Dialog title={modal === 'delete-collection' ? 'コレクションを削除' : 'レコードを削除'} close={() => modal = ''}>
  <p>{modal === 'delete-collection' ? `「${collection.name}」とそのレコードを削除します。` : `${record ? 1 : selected.length} 件のレコードを削除します。`}</p>
  <div class="dialog-actions"><Button variant="outline" onclick={() => modal = ''}>キャンセル</Button><Button variant="danger" onclick={remove} disabled={busy}>削除</Button></div>
</Dialog>{/if}
