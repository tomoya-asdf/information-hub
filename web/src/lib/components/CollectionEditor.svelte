<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, parseObject, pretty, type Collection } from '$lib/api';
  import { nameSchema, slugSchema } from '$lib/validation';
  import { Braces } from '$lib/icons';
  import Dialog from './Dialog.svelte';
  import Button from './ui/button/button.svelte';
  let { existing, close, saved }: { existing?: Collection; close: () => void; saved: (c: Collection) => void | Promise<void> } = $props();
  let slug = $state('');
  let name = $state('');
  let description = $state('');
  let definition = $state('');
  let busy = $state(false);
  let problem = $state('');

  onMount(() => {
    slug = existing?.slug ?? ''; name = existing?.name ?? ''; description = existing?.description ?? '';
    definition = pretty(existing ? { schema: existing.schema, unique: existing.unique ?? [], relations: existing.relations ?? [] } : {
      schema: { type: 'object', properties: { title: { type: 'string', title: 'タイトル' }, status: { type: 'string', title: '状態' } }, required: ['title'], additionalProperties: false },
      unique: [], relations: [],
    });
  });

  let kind=$state('image');
  let key=$state('');
  let caption=$state('');
  function addColumn(){
    try{
      if(!/^[a-zA-Z][a-zA-Z0-9_-]*$/.test(key))throw Error('列の識別子を入力してください');
      const config=parseObject(definition);
      const schema=config.schema as Record<string,unknown>;
      const props=(schema.properties??={}) as Record<string,unknown>;
      if(Object.hasOwn(props,key))throw Error('同じ列が存在します');
      props[key]={type:'object',title:caption.trim()||key,'x-attachment':kind};
      definition=pretty(config);key='';caption='';problem='';
    }catch(e){problem=errorMessage(e)}
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault(); problem = ''; busy = true;
    try {
      const id = slugSchema.safeParse(slug.trim()); const label = nameSchema.safeParse(name);
      if (!id.success) throw new Error(id.error.issues[0].message);
      if (!label.success) throw new Error(label.error.issues[0].message);
      const config = parseObject(definition);
      const value = await api<Collection>(existing ? `/collections/${existing.slug}` : '/collections', existing ? 'PUT' : 'POST', { ...config, slug: id.data, name: label.data, description });
      await saved(value); close();
    } catch (e) { problem = errorMessage(e); } finally { busy = false; }
  }
</script>

<Dialog title={existing ? 'スキーマを編集' : 'コレクションを作成'} {close} wide>
  <form class="form-stack" onsubmit={submit}>
    <div class="form-grid"><label>名前<input bind:value={name} placeholder="例：プロジェクト" required /></label><label>識別子<input bind:value={slug} placeholder="projects" required readonly={!!existing} /></label></div>
    <label>説明<input bind:value={description} placeholder="保存するデータの概要" /></label>
    <details><summary>画像・ファイル列を追加</summary>
      <div class="form-grid">
        <label>列形式<select bind:value={kind}><option value="image">画像</option><option value="file">ファイル</option></select></label>
        <label>列キー<input placeholder="cover" bind:value={key}/></label>
        <label>列の表示名<input placeholder="表紙" bind:value={caption}/></label>
        <Button variant="outline" onclick={addColumn}>定義に追加</Button>
      </div>
    </details>
    <label><span class="inline"><Braces size={15} /> スキーマ定義</span><textarea rows="13" class="code-input" bind:value={definition} spellcheck="false" required></textarea><small>JSON Schema 2020-12。unique に一意キーの配列、relations に関連フィールドを指定できます。</small></label>
    {#if problem}<p role="alert" class="error-box">{problem}</p>{/if}
    <div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button type="submit" disabled={busy}>{existing ? '保存' : '作成'}</Button></div>
  </form>
</Dialog>
