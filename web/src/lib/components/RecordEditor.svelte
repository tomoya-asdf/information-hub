<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, parseObject, pretty, type Collection, type RecordItem } from '$lib/api';
  import { validateData } from '$lib/validation';
  import Dialog from './Dialog.svelte';
  import Button from './ui/button/button.svelte';

  let { collection, record, close, saved }: { collection: Collection; record?: RecordItem; close: () => void; saved: () => void | Promise<void> } = $props();
  type Property = { title?: string; type?: string; format?: string; enum?: unknown[] };
  const fields = $derived(Object.entries((collection.schema.properties ?? {}) as Record<string, Property>));
  const required = $derived((collection.schema.required ?? []) as string[]);
  let values = $state<Record<string, unknown>>({});
  let raw = $state('');
  let jsonMode = $state(false);
  let problem = $state('');
  let busy = $state(false);
  onMount(() => { const initial = { ...record?.data }; values = initial; raw = pretty(initial); jsonMode = fields.length === 0; });

  function set(field: string, value: unknown) {
    const next = { ...values };
    if (value === undefined) delete next[field]; else next[field] = value;
    values = next;
  }
  function toggle() {
    problem = '';
    try { if (jsonMode) values = parseObject(raw); else raw = pretty(values); jsonMode = !jsonMode; }
    catch (e) { problem = errorMessage(e); }
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault(); busy = true; problem = '';
    try {
      const data = jsonMode ? parseObject(raw) : values;
      await validateData(collection.schema, data);
      const base = `/collections/${collection.slug}/records`;
      await api(record ? `${base}/${record.id}` : base, record ? 'PUT' : 'POST', { data, ...(record ? { revision: record.revision } : {}) });
      await saved(); close();
    } catch (e) { problem = errorMessage(e); } finally { busy = false; }
  }
</script>

<Dialog title={record ? 'レコードを編集' : 'レコードを追加'} description={collection.name} {close}>
  <form class="form-stack" onsubmit={submit}>
    <div class="form-mode"><span>{jsonMode ? 'JSON エディター' : 'フィールド入力'}</span>{#if fields.length}<Button size="sm" variant="outline" onclick={toggle}>{jsonMode ? 'フィールド表示' : 'JSON 表示'}</Button>{/if}</div>
    {#if jsonMode}<label>データ<textarea class="code-input" rows="10" bind:value={raw} spellcheck="false" required></textarea></label>
    {:else}
      {#each fields as [key, property] (key)}
        <label>{property?.title || key}{#if required.includes(key)} <span aria-hidden="true">*</span>{/if}
          {#if Array.isArray(property?.enum)}
            <select value={values[key] === undefined ? '' : JSON.stringify(values[key])} required={required.includes(key)} onchange={(e) => set(key, e.currentTarget.value === '' ? undefined : JSON.parse(e.currentTarget.value))}>
              <option value="">選択してください</option>{#each property.enum as option}<option value={JSON.stringify(option)}>{String(option)}</option>{/each}
            </select>
          {:else if property?.type === 'boolean'}
            <select value={values[key] === undefined ? '' : String(values[key])} required={required.includes(key)} onchange={(e) => set(key, e.currentTarget.value === '' ? undefined : e.currentTarget.value === 'true')}><option value="">未設定</option><option value="true">はい</option><option value="false">いいえ</option></select>
          {:else if property?.type === 'number' || property?.type === 'integer'}
            <input type="number" step={property.type === 'integer' ? '1' : 'any'} value={values[key] as number | undefined} required={required.includes(key)} oninput={(e) => set(key, e.currentTarget.value === '' ? undefined : e.currentTarget.valueAsNumber)} />
          {:else if property?.type === 'string'}
            <input type={property.format === 'date' ? 'date' : 'text'} value={values[key] as string | undefined} required={required.includes(key)} placeholder={property.format === 'date-time' ? '2026-01-01T09:00:00+09:00' : ''} oninput={(e) => set(key, e.currentTarget.value)} />
          {:else}
            <input value={values[key] === undefined ? '' : JSON.stringify(values[key])} readonly placeholder="JSON 表示で編集" />
          {/if}
        </label>
      {/each}
    {/if}
    {#if problem}<p class="error-box" role="alert">{problem}</p>{/if}
    <div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button type="submit" disabled={busy}>{record ? '保存' : '追加'}</Button></div>
  </form>
</Dialog>
