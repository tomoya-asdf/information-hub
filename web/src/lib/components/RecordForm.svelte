<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, parseObject, pretty, type Collection, type RecordItem } from '$lib/api';
  import { validateData } from '$lib/validation';
  import AttachmentField from './AttachmentField.svelte';
  import Suggestions from './Suggestions.svelte';
  import type { Workspace } from '$lib/designer.svelte';
  import type { Widget, QueryResult } from '$lib/api';
  import { fill, initial, type Fields } from '$lib/forms';
  import Button from './ui/button/button.svelte';

  let { workspace, widget, readonly = false, collection, record, copy, close, saved }: { workspace?: Workspace; widget?: Widget; readonly?: boolean;  collection: Collection; record?: RecordItem; copy?: Record<string, unknown>; close?: () => void; saved: () => void | Promise<void> } = $props();
  const properties = $derived((collection.schema.properties ?? {}) as Fields);
  const fields = $derived(Object.entries(properties).sort((a,b) =>
    (a[1]?.['x-order'] ?? 0) - (b[1]?.['x-order'] ?? 0)));
  const required = $derived((collection.schema.required ?? []) as string[]);
  let values = $state<Record<string, unknown>>({});
  let raw = $state('');
  let jsonMode = $state(false);
  let problem = $state('');
  let busy = $state(false);
  let uploading=$state(0);
  const calculated = $derived(fields.some(([,f])=>f?.['x-formula']||f?.['x-calc']));
  let preview = $state<Record<string,unknown>>({});
  let choices = $state<Record<string,RecordItem[]>>({});
  const resolve = (data:Record<string,unknown>) => calculated ? api<Record<string,unknown>>('/collections/'+collection.slug+'/calculate','POST',{data}) : Promise.resolve(data);
  $effect(()=>{
    const data=values;
    if(!calculated)return;
    let active=true;
    const timer=setTimeout(()=>resolve(data).then(out=>{if(active)preview=out}).catch(()=>{if(active)preview={}}),120);
    return ()=>{active=false;clearTimeout(timer)};
  });
  $effect(()=>{
    if(workspace && widget)workspace.values.set(widget.id,values);
  });
  onMount(()=>{
    for (const rel of collection.relations ?? []) {
      api<QueryResult>('/query','POST',{collection:rel.collection,limit:500}).then(r=>choices[rel.field]=r.records).catch(e=>problem=errorMessage(e));
    }
  });
  function reset() {
    values = record ? { ...record.data } : copy ? { ...copy } : initial(properties, values);
    raw = pretty(values);
    jsonMode = fields.length === 0;
  }
  onMount(reset);

  function set(field: string, value: unknown) {
    const next = { ...values };
    if (value === undefined) delete next[field]; else next[field] = value;
    values = next;
    void workspace?.trigger(widget?.options?.onChange,{row:next,value,field});
  }
  async function toggle() {
    problem = '';
    try { if (jsonMode) values = parseObject(raw); else raw = pretty(await resolve(values)); jsonMode = !jsonMode; }
    catch (e) { problem = errorMessage(e); }
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault(); if (busy || uploading) return; busy = true; problem = '';
    try {
      const data = await resolve(jsonMode ? parseObject(raw) : values);
      if (workspace && widget?.options?.beforeSave) await workspace.run(String(widget.options.beforeSave),{row:data});
      await validateData(collection.schema, data);
      const base = `/collections/${collection.slug}/records`;
      const result = await api<RecordItem>(record ? `${base}/${record.id}` : base, record ? 'PUT' : 'POST', { data, ...(record ? { revision: record.revision } : {}) });
      await saved(); await workspace?.trigger(widget?.options?.afterSave,{row:result.data,selected:result}); if (close) close(); else reset();
    } catch (e) { problem = errorMessage(e); } finally { busy = false; }
  }
</script>

  <form class="form-stack" aria-label={collection.name} onsubmit={submit}>
    <fieldset disabled={busy || readonly} class="form-stack">
    {#if close}
    <div class="form-mode"><span>{jsonMode ? 'JSON エディター' : 'フィールド入力'}</span>{#if fields.length}<Button size="sm" variant="outline" disabled={uploading>0} onclick={toggle}>{jsonMode ? 'フィールド表示' : 'JSON 表示'}</Button>{/if}</div>{/if}
    {#if jsonMode}<label>データ<textarea class="code-input" rows="10" bind:value={raw} spellcheck="false" required></textarea></label>
    {:else}
      <div class="entries" class:compact={!close}>
      {#each fields as [key, property] (key)}
        {@const relation=collection.relations?.find(r=>r.field===key)}
        <div class:wide={!!property?.['x-sources']}>
        {#if property?.['x-attachment']}
          <span>{property.title || key}{required.includes(key)?' *':''}</span>
          <AttachmentField title={property.title||key} value={values[key]} image={property['x-attachment']==='image'} pending={v=>uploading+=v?1:-1} change={v=>set(key,v)}/>
        {:else}
        <label>{property?.title || key}{#if required.includes(key)} <span aria-hidden="true">*</span>{/if}
          {#if relation}
            <select multiple={!!relation.many} required={required.includes(key)} onchange={e=>set(key,relation.many?Array.from(e.currentTarget.selectedOptions,o=>o.value):e.currentTarget.value||undefined)}>
              {#if !relation.many}<option value="">選択してください</option>{/if}
              {#each choices[key] ?? [] as item}
                <option value={item.id} selected={relation.many?(values[key] as string[] ?? []).includes(item.id):values[key]===item.id}>{String(item.data[relation.label ?? 'name'] ?? item.data.title ?? item.id)}</option>
              {/each}
            </select>
            {#if values[key] && !relation.many}<a href={'#collections/'+relation.collection+'/'+values[key]}>参照先を表示</a>{/if}
          {:else if property?.['x-calc'] || property?.['x-formula']}
            <input readonly value={preview[key] ?? ''} placeholder="自動計算" />
          {:else if Array.isArray(property?.enum)}
            <select value={values[key] === undefined ? '' : JSON.stringify(values[key])} required={required.includes(key)} onchange={(e) => set(key, e.currentTarget.value === '' ? undefined : JSON.parse(e.currentTarget.value))}>
              <option value="">選択してください</option>{#each property.enum as option}<option value={JSON.stringify(option)}>{String(option)}</option>{/each}
            </select>
          {:else if property?.type === 'boolean'}
            <select value={values[key] === undefined ? '' : String(values[key])} required={required.includes(key)} onchange={(e) => set(key, e.currentTarget.value === '' ? undefined : e.currentTarget.value === 'true')}><option value="">未設定</option><option value="true">はい</option><option value="false">いいえ</option></select>
          {:else if property?.type === 'number' || property?.type === 'integer'}
            <input type="number" step={property.type === 'integer' ? '1' : 'any'} inputmode="decimal" value={values[key] as number | undefined} required={required.includes(key)} oninput={(e) => set(key, e.currentTarget.value === '' ? undefined : e.currentTarget.valueAsNumber)} />
          {:else if property?.type === 'string'}
            <input type={property.format === 'date' ? 'date' : 'text'} value={values[key] as string | undefined} required={required.includes(key)} placeholder={property.format === 'date-time' ? '2026-01-01T09:00:00+09:00' : ''} oninput={(e) => set(key, e.currentTarget.value)} />
          {:else}
            <input value={values[key] === undefined ? '' : JSON.stringify(values[key])} readonly placeholder="JSON 表示で編集" />
          {/if}
        </label>
        {/if}
        {#if property?.['x-sources']}
          <Suggestions field={property} collection={collection.slug} value={values[key]}
            choose={(source,row) => values = fill(properties,values,key,source,row)} />
        {/if}
        </div>
      {/each}
      </div>
    {/if}
    </fieldset>
    {#if problem}<p class="error-box" role="alert">{problem}</p>{/if}
    <div class="dialog-actions">{#if close}<Button variant="outline" onclick={close}>キャンセル</Button>{/if}<Button type="submit" disabled={busy || uploading>0 || readonly}>{record ? '保存' : close ? '追加' : collection.name + 'を登録'}</Button></div>
  </form>

<style>
  .entries { display:grid; gap:12px; min-width:0 }
  .entries > div { min-width:0; display:grid; gap:5px; align-content:start }
  .compact { grid-template-columns:repeat(auto-fit,minmax(min(100%,145px),1fr)) }
  .wide { grid-column:1/-1 }
  .wide :global(.button) { justify-self:start }
  fieldset { padding:0; border:0 }
  form { padding:4px }
</style>
