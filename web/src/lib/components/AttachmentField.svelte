<script lang="ts">
  import { onDestroy } from 'svelte';
  import { api, errorMessage } from '$lib/api';
  import { upload, uploadKey, attachment, imageFile, urlFor, type Attachment } from '$lib/attachments';
  let { value, image=false, change, pending, title }:{value:unknown;image?:boolean;change:(v?:Attachment)=>void;pending?:(v:boolean)=>void;title:string}=$props();
  const current=$derived(attachment(value));
  let file=$state<File>();
  let controller=$state<AbortController>();
  let progress=$state(0);
  let error=$state('');
  async function send(f: File) {
    file=f; progress=0; error='';
    const active=new AbortController();
    controller=active;
    pending?.(true);
    try {
      const result=await upload(f,active.signal,p=>progress=p);
      active.signal.throwIfAborted();
      if(image&&!imageFile(result))throw Error('JPEG、PNG、GIF、WebP を選んでください');
      change(result); file=undefined;
    }catch(e){error=active.signal.aborted?'一時停止中':errorMessage(e);active.abort()}
    finally{ controller=undefined;pending?.(false) }
  }
  async function cancel(){
    if(!file)return;
    const key=uploadKey(file),id=localStorage.getItem(key);
    localStorage.removeItem(key);
    file=undefined;error='';
    if(id)try{await api('/uploads/'+id,'DELETE')}catch(e){error=errorMessage(e)}
  }
  onDestroy(()=>controller?.abort());
</script>

<div class="attachment">
  {#if current}
    <a href={urlFor(current)} download={current.name}>
      {#if imageFile(current)}<img src={urlFor(current)+'?preview=1'} alt={current.name}/>{/if}
      {current.name}（{Math.ceil(current.size/1024).toLocaleString()} KB）
    </a>
    <button type="button" disabled={!!controller} onclick={()=>change()}>取り外す</button>
  {/if}
  <input type="file" aria-label={title} disabled={!!controller} accept={image?'image/jpeg,image/png,image/webp,image/gif':undefined}
    onchange={e=>{const item=e.currentTarget.files?.[0];e.currentTarget.value='';if(item)void send(item)}} />
  {#if file}
    <span>{file.name} · {progress}%</span><progress max="100" value={progress}></progress>
    {#if controller}<button type="button" onclick={()=>controller?.abort()}>一時停止</button>
    {:else}<button type="button" onclick={()=>file&&send(file)}>再開</button> <button type="button" onclick={cancel}>中止</button>{/if}
  {/if}
  {#if error}<small role="alert">{error}</small>{/if}
</div>
<style>
  .attachment {min-width:0; display:grid; gap:6px;overflow-wrap:anywhere}
  img{display:block;max-height:140px;max-width:100%;border-radius:8px}
  input,progress{min-width:0;max-width:100%}
  a,button{color:var(--accent-ink);text-align:left;text-decoration:underline}
  small{color:var(--danger)}
</style>