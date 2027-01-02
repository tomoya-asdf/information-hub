<script lang="ts">
  import { untrack, onMount } from 'svelte';
  import { api, pretty, errorMessage, type Collection, type SavedQuery, type QueryResult, type Query } from '$lib/api';
  import Dialog from './Dialog.svelte';
  import Button from './ui/button/button.svelte';
  import DataTable from './DataTable.svelte';

  let { collections, selected, save, close }: { collections: Collection[]; selected?: SavedQuery; save:(raw:string)=>Promise<void>; close:()=>void }=$props();
  let draft=$state<SavedQuery>(untrack(()=>structuredClone($state.snapshot(selected ?? {slug:'',name:'',query:{collection:collections[0]?.slug ?? ''}}))));
  let q=$derived(draft.query);
  let raw=$state('');
  let advanced=$state(false);
  let busy=$state(false);
  let result=$state<QueryResult>();
  let error=$state('');
  let params=$state(untrack(()=>pretty(draft.query.params ?? {})));
  let external=$state<{slug:string;format:string}[]>([]);
  onMount(()=>{api<typeof external>('/sources').then(list=>external=list).catch(e=>error=errorMessage(e))});
  const source=$derived(collections.find(c=>c.slug===q.collection));
  const rows=$derived(result?.groups.length?result.groups:result?.records.map(r=>r.data) ?? []);
  const columns=$derived([...new Set(rows.flatMap(Object.keys))].map(id=>({id,label:id})));
  function prepare(): SavedQuery {
    const obj=advanced ? JSON.parse(raw) : draft;
    if(!obj?.query?.collection)throw Error('コレクションを指定してください');
    if(!advanced) obj.query.params=JSON.parse(params);
    return obj;
  }
  function toggle(){
    try {
      const obj=prepare();
      if(advanced){draft=obj;params=pretty(obj.query.params ?? {})} else raw=pretty(obj);
      advanced=!advanced;error='';
    } catch(e){error=errorMessage(e)}
  }
  async function submit(preview=false){
    busy=true;error='';
    try {
      const obj=prepare();
      if(preview)result=await api('/query','POST',obj.query);
      else {await save(JSON.stringify(obj));close()}
    } catch(e){error=errorMessage(e)} finally{busy=false}
  }
  function join(collection='',local='',foreign='$id'){
    (q.joins??=[]).push({collection,as:'link'+((q.joins?.length??0)+1),local,foreign,kind:'left'});
  }
  function op(value:string){
    if(!value){delete q.mutation;return}
    q.mutation={action:value as NonNullable<Query['mutation']>['action'],values:[]};
  }
</script>

<Dialog title={selected?'クエリを編集':'クエリを作成'} wide {close}>
 <form class="form-stack" onsubmit={e=>{e.preventDefault();void submit()}}>
  <div class="form-mode">クエリデザイナー<Button size="sm" variant="outline" onclick={toggle}>{advanced?'デザイン表示':'JSON 表示'}</Button></div>
  {#if advanced}
    <label>クエリ JSON<textarea class="code-input" bind:value={raw} rows="16"></textarea></label>
  {:else}
    <div class="form-grid">
      <label>名前<input required bind:value={draft.name}/></label>
      <label>識別子<input required bind:value={draft.slug} readonly={!!selected}/></label>
      <label>コレクション<select required bind:value={q.collection}>{#each collections as item}<option value={item.slug}>{item.name}</option>{/each}{#each external as item}<option value={'@'+item.slug}>外部 · {item.slug}（{item.format}）</option>{/each}</select></label>
      <label>取得上限<input type="number" min="1" max="500" placeholder="100" bind:value={q.limit}/></label>
    </div>
    <datalist id="query-fields"><option value="$id"></option><option value="$updatedAt"></option>{#each Object.keys(source?.schema.properties ?? {}) as field}<option value={field}></option>{/each}</datalist>
    <details open><summary>抽出と並べ替え</summary>
      <label>抽出条件（JavaScript）<input bind:value={q.where} placeholder="row.price >= params.min && row.active" /></label>
      <div class="inline">
        <Button size="sm" variant="outline" onclick={()=> (q.filters??=[]).push({field:'',op:'eq',value:''})}>条件を追加</Button>
        <Button size="sm" variant="outline" onclick={()=> (q.sort??=[]).push({field:''})}>並べ替えを追加</Button>
      </div>
      {#each q.filters ?? [] as f,i}
        <div class="line"><input aria-label="条件列" list="query-fields" bind:value={f.field}/>
          <select aria-label="比較" bind:value={f.op}>{#each ['eq','ne','gt','gte','lt','lte','in','exists','contains','dateRange'] as op}<option>{op}</option>{/each}</select>
          <input aria-label="比較値" value={typeof f.value==='string'?f.value:JSON.stringify(f.value)} onchange={e=>{try{f.value=JSON.parse(e.currentTarget.value)}catch{f.value=e.currentTarget.value}}}/>
          <Button variant="ghost" onclick={()=>q.filters?.splice(i,1)}>削除</Button></div>
      {/each}
      {#each q.sort ?? [] as s,i}
        <div class="line"><input list="query-fields" aria-label="並べ替え列" bind:value={s.field}/><label class="check-label"><input type="checkbox" bind:checked={s.desc}/>降順</label><Button variant="ghost" onclick={()=>q.sort?.splice(i,1)}>削除</Button></div>
      {/each}
    </details>
    <details><summary>結合・計算列・パラメーター</summary>
      <div class="inline"><Button size="sm" variant="outline" onclick={()=>join()}>結合を追加</Button>
        {#each source?.relations ?? [] as rel}<Button size="sm" variant="outline" onclick={()=>join(rel.collection,rel.field)}>関連　{rel.field}</Button>{/each}
        <Button size="sm" variant="outline" onclick={()=> (q.columns??=[]).push({as:'',expr:''})}>計算列を追加</Button></div>
      {#each q.joins ?? [] as j,i}
        <div class="line">
          <select aria-label="結合方式" bind:value={j.kind}><option value="left">左外部</option><option value="inner">内部</option></select>
          <input aria-label="結合元" list="query-fields" placeholder="参照項目" bind:value={j.local}/>
          <select aria-label="結合先" bind:value={j.collection}><option value="">選択</option>{#each collections as c}<option value={c.slug}>{c.name}</option>{/each}</select>
          <input aria-label="結合キー" bind:value={j.foreign}/><input aria-label="結合名" bind:value={j.as}/>
          <Button variant="ghost" onclick={()=>q.joins?.splice(i,1)}>削除</Button>
        </div>
      {/each}
      {#each q.columns ?? [] as f,i}
        <div class="line"><input placeholder="出力名" bind:value={f.as}/><input placeholder="row.qty * row.link1.price" bind:value={f.expr}/><Button variant="ghost" onclick={()=>q.columns?.splice(i,1)}>削除</Button></div>
      {/each}
      <label>パラメーター JSON<input bind:value={params}/></label>
    </details>
    <details><summary>集計・クロス集計</summary>
      <div class="form-grid"><label>グループ化（カンマ区切り）<input list="query-fields" value={q.groupBy?.join(',') ?? ''} onchange={e=>q.groupBy=e.currentTarget.value.split(',').map(s=>s.trim()).filter(Boolean)}/></label><label>列見出しにする項目<input list="query-fields" bind:value={q.pivot}/></label></div>
      {#each q.metrics ?? [] as m,i}
        <div class="line"><select aria-label="集計方法" bind:value={m.op}>{#each ['sum','avg','min','max','count'] as op}<option>{op}</option>{/each}</select><input list="query-fields" placeholder="対象項目" bind:value={m.field}/><input placeholder="出力名" bind:value={m.as}/><Button variant="ghost" onclick={()=>q.metrics?.splice(i,1)}>削除</Button></div>
      {/each}
      <Button size="sm" variant="outline" onclick={()=> (q.metrics??=[]).push({op:'count',as:'count'})}>集計を追加</Button>
    </details>
    <details open={!!q.mutation}><summary>レコード操作</summary>
      <label>処理<select disabled={q.collection.startsWith('@')} value={q.mutation?.action ?? ''} onchange={e=>op(e.currentTarget.value)}><option value="">参照</option><option value="create">追加</option><option value="update">更新</option><option value="delete">削除</option></select></label>
      {#if q.mutation}
        <small>取得上限までが操作対象です。保存後にプレビューし、確認してから実行できます。</small>
        {#if q.mutation.action==='create'}<label>追加先<select bind:value={q.mutation.target}><option value="">同じコレクション</option>{#each collections as c}<option value={c.slug}>{c.name}</option>{/each}</select></label>{/if}
        {#if q.mutation.action!=='delete'}
          {#each q.mutation.values ?? [] as f,i}
            <div class="line"><input placeholder="項目" bind:value={f.as}/><input placeholder="row.price * 1.1" bind:value={f.expr}/><Button variant="ghost" onclick={()=>q.mutation?.values?.splice(i,1)}>削除</Button></div>
          {/each}
          <Button size="sm" variant="outline" onclick={()=>{if(q.mutation)(q.mutation.values??=[]).push({as:'',expr:''})}}>書き込み項目を追加</Button>
        {/if}
      {/if}
    </details>
  {/if}
  {#if result}<p>一致　{result.total}件</p><DataTable rows={rows.slice(0,10)} {columns}/>{/if}
  {#if error}<p role="alert" class="error-box">{error}</p>{/if}
  <div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button variant="outline" disabled={busy} onclick={()=>submit(true)}>プレビュー</Button><Button type="submit" disabled={busy}>保存</Button></div>
 </form>
</Dialog>
<style>
 details { border-top:1px solid var(--line); padding-top:9px }
 details > * + * { margin-top:9px }
 .line { display:flex; gap:6px; align-items:center }
 .line input:not([type=checkbox]), .line select { min-width:0; flex:1 }
 .inline { flex-wrap:wrap }
</style>
