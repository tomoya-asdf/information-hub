<script lang="ts">
  import { api, display, errorMessage, pretty, type Collection, type QueryResult } from '$lib/api';
  import {attachment, urlFor, imageFile} from '$lib/attachments';
  import Dialog from './Dialog.svelte';

  let { collections = [], collection, data, recordID, close }: { collections?: Collection[]; collection?: string; data: Record<string, unknown>; recordID?: string; close: () => void } = $props();
  const references = $derived(collections.flatMap(source =>
    (source.relations ?? []).filter(r => r.collection === collection).map(r => ({source, relation:r}))));
  const related = $derived(references.map(({source, relation}) => ({
    title: source.name + ' · ' + relation.field,
    result: recordID ? api<QueryResult>('/query', 'POST', {
      collection:source.slug, limit:20,
      filters:[{field:relation.field, op:relation.many ? 'contains' : 'eq', value:recordID}]
    }) : undefined,
  })));
</script>

<Dialog title={recordID ? 'レコードの詳細' : '行の詳細'} description={recordID} {close} closeLabel="閉じる" wide>
  {#each Object.values(data) as value}
    {@const file=attachment(value)}
    {#if file}<p><a href={urlFor(file)} download={file.name}>{#if imageFile(file)}<img src={urlFor(file)+'?preview=1'} alt={file.name} style="max-width:100%;max-height:45vh" />{/if}↓ {file.name}</a></p>{/if}
  {/each}
  <pre>{pretty(data)}</pre>
  {#if recordID && related.length}
    <h3>このレコードを参照しているデータ</h3>
    {#each related as ref}
      <section>
        <strong>{ref.title}</strong>
        {#await ref.result}
          <p>読み込み中…</p>
        {:then result}
          <small>{result?.total ?? 0} 件（最大20件表示）</small>
          {#each result?.records ?? [] as item}
            <p><a href={'#collections/'+item.collection+'/'+item.id} onclick={close}>{display(item.data.title ?? item.data.name ?? item.id)}</a></p>
          {/each}
        {:catch err}<p class="error-box">{errorMessage(err)}</p>{/await}
      </section>
    {/each}
  {/if}
</Dialog>
