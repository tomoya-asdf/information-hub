<script lang="ts">
  import { untrack } from 'svelte';
  import { api, errorMessage, type Collection } from '$lib/api';
  import Dialog from './Dialog.svelte';
  import Button from './ui/button/button.svelte';
  let {collections, collection,edit,close,saved}:{collections:Collection[]; collection:Collection; edit:boolean; close:()=>void;saved:()=>Promise<void>}=$props();
  let links=$state<NonNullable<Collection['relations']>>(untrack(()=>structuredClone($state.snapshot(collection.relations ?? []))));
  let problem=$state('');
  let busy=$state(false);
  const properties=$derived((collection.schema.properties ?? {}) as Record<string,{type:string}>);
  const incoming=$derived(collections.flatMap(c=>c.relations?.filter(r=>r.collection===collection.slug).map(r=>({c,r})) ?? []));
  function find(slug:string){return collections.find(c=>c.slug===slug)}
  async function save(){
    busy=true;
    try{
      const fields={...properties};
      for(const link of links){
        if (!link.field.trim() || Object.hasOwn(Object.prototype,link.field))throw Error('参照項目を指定してください');
        if(!fields[link.field])fields[link.field]=link.many?{type:'array'}:{type:'string'};
        if(fields[link.field].type!==(link.many?'array':'string'))throw Error('既存の項目型が一致しません。新しい項目名を指定してください。');
      }
      const {slug,name,description,schema,unique}=collection;
      await api('/collections/'+slug,'PUT',{slug,name,description,schema:{...schema,properties:fields},unique,relations:links});
      await saved();close();
    }catch(err){problem=errorMessage(err)}finally{busy=false}
  }
</script>
<Dialog wide title="リレーション" {close} description="ID で関連付けます。新しい参照項目は保存時に作成します。">
 <div class="form-stack">
  <h3>関連図</h3>
  {#each incoming as {c,r}}
    <div class="edge"><a href={'#collections/'+c.slug} onclick={close}>{c.name} · {r.field}</a><span>{r.one?'1': '多'} → {r.many?'多':'1'}</span><strong>{collection.name}</strong></div>
  {/each}
  {#each links as link}
    <div class="edge"><strong>{collection.name} · {link.field}</strong><span>{link.one?'1':'多'} → {link.many?'多':'1'}</span><a href={'#collections/'+link.collection} onclick={close}>{find(link.collection)?.name}</a></div>
  {/each}
  {#if !incoming.length && !links.length}<p>関連はありません。</p>{/if}
  {#if edit}
    <datalist id="relation-fields">{#each Object.keys(properties) as field}<option value={field}></option>{/each}</datalist>
    {#each links as link,i}
      {@const target=find(link.collection)}
      <div class="panel form-stack settings-card">
        <div class="form-grid">
          <label>参照項目<input list="relation-fields" placeholder="customerId" bind:value={link.field}/></label>
          <label>参照先<select bind:value={link.collection}>{#each collections as c}<option value={c.slug}>{c.name}</option>{/each}</select></label>
          <label>関連の種類<select value={link.many?'many':link.one?'one':'single'} onchange={e=>{link.one=e.currentTarget.value==='one';link.many=e.currentTarget.value==='many';if(link.many)delete link.onUpdate}}>
            <option value="one">1対1</option><option value="single">1対多（この項目が多側）</option><option value="many">多対多</option></select></label>
          <label>表示名<select bind:value={link.label}><option value="">自動</option>{#each Object.keys(target?.schema.properties ?? {}) as key}<option>{key}</option>{/each}</select></label>
          <label>参照先の削除時<select bind:value={link.onDelete}><option value="restrict">削除を禁止</option><option value="unlink">関連を解除</option><option value="cascade">関連レコードも削除</option></select></label>
          {#if !link.many}
            <label>連鎖更新（自項目名と参照先項目名の対応）<input placeholder={'{"customerName":"name"}'} value={JSON.stringify(link.onUpdate ?? {})} onchange={e=>{try{link.onUpdate=JSON.parse(e.currentTarget.value);problem=''}catch{problem='対応を JSON で入力してください'}}}/></label>
          {/if}
        </div>
        <Button size="sm" variant="ghost" onclick={()=>links.splice(i,1)}>関連を解除</Button>
      </div>
    {/each}
    <Button variant="outline" onclick={()=>links.push({field:'',collection:collections.find(c=>c.slug!==collection.slug)?.slug ?? collection.slug,onDelete:'restrict'})}>関連を追加</Button>
  {/if}
  {#if problem}<p class="error-box" role="alert">{problem}</p>{/if}
  <div class="dialog-actions"><Button variant="outline" onclick={close}>閉じる</Button>{#if edit}<Button disabled={busy} onclick={save}>保存</Button>{/if}</div>
 </div>
</Dialog>
<style>
 .edge {display:grid;grid-template-columns:1fr auto 1fr;gap:12px;align-items:center}
 .edge a,.edge strong {border:1px solid var(--line);padding:10px;border-radius:8px;overflow-wrap:anywhere}
 .edge a {color:var(--accent-ink);background:var(--accent-surface)}
</style>
