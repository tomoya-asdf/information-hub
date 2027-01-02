<script lang="ts">
  import {onMount} from 'svelte';
  import {api, errorMessage, pretty, type Notify, type QueryResult} from '$lib/api';
  import type {Attachment} from '$lib/attachments';
  import AttachmentField from './AttachmentField.svelte';
  import Button from './ui/button/button.svelte';
  let {notify}:{notify:Notify}=$props();
  type Source={slug:string;format:string;managed?:boolean};
  let list=$state<Source[]>([]);
  let slug=$state(''),format=$state('json'),url=$state(''),path=$state(''),mode=$state('url');
  let file=$state<Attachment>();
  let busy=$state(false),uploading=$state(false),error=$state(''),preview=$state('');
  async function load(){list=await api('/sources')}
  async function act(fn:()=>Promise<void>){
    error='';busy=true;preview='';
    try{await fn()}catch(e){error=errorMessage(e)}finally{busy=false}
  }
  onMount(()=>{void act(load)});
  async function save(){
    if(list.some(x=>x.slug===slug)&&!confirm('同じ識別子の接続設定を置き換えますか？'))return;
    await api('/sources/'+slug,'PUT',{format,path:format==='json'?path:'',...(mode==='url'?{url}:{fileId:file?.fileId})});
    slug='';url='';path='';file=undefined;await load();notify('データソースを保存しました');
  }
</script>
<section class="panel settings-card form-stack">
  <h2>外部データソース</h2>
  <p>登録したデータは全ユーザーがクエリとダッシュボードで参照できます。認証付き API と PostgreSQL はサーバーの HUB_DATA_SOURCES に設定します。</p>
  <form class="form-stack" onsubmit={e=>{e.preventDefault();void act(save)}}>
    <div class="form-grid">
      <label>接続先の識別子<input bind:value={slug} pattern="[a-z0-9][a-z0-9_\-]*" maxlength="64" required/></label>
      <label>形式<select bind:value={format}><option value="json">JSON</option><option value="csv">CSV</option></select></label>
      <label>取得元<select bind:value={mode}><option value="url">外部 API・HTTPS URL</option><option value="file">ファイル</option></select></label>
      {#if format==='json'}<label>配列のパス<input placeholder="data.items" bind:value={path}/></label>{/if}
    </div>
    {#if mode==='url'}<label>HTTPS URL<input type="url" bind:value={url} required placeholder="https://example.org/items.json"/></label>
    {:else}<AttachmentField title="データファイル" value={file} change={v=>file=v} pending={v=>uploading=v}/>{/if}
    <small>UTF-8、最大16 MiB・10,000行。CSV の先頭行には列名が必要です。</small>
    <div><Button type="submit" disabled={busy||uploading||(mode==='file'&&!file)}>接続先を保存</Button></div>
  </form>
  {#if error}<p role="alert" class="error-box">{error}</p>{/if}
  {#each list as item}
    <div class="inline">
      <strong>{item.slug} · {item.format}</strong>
      <Button variant="outline" disabled={busy} onclick={()=>act(async()=>{
        const data=await api<QueryResult>('/query','POST',{collection:'@'+item.slug,limit:5});
        preview=pretty(data.records.map(r=>r.data));
      })}>プレビュー</Button>
      {#if !item.managed}<Button variant="ghost" onclick={()=>act(async()=>{if(confirm('接続設定を削除しますか？')){await api('/sources/'+item.slug,'DELETE');await load()}})}>削除</Button>{/if}
    </div>
  {/each}
  {#if preview}<pre>{preview}</pre>{/if}
</section>
<style>.inline{flex-wrap:wrap}pre{white-space:pre-wrap;overflow-wrap:anywhere}</style>