<script lang="ts">
  import { display, type Widget } from '$lib/api';

  let { locked, widget, rows, selected, select }: {
    locked: boolean; widget: Widget; rows: Record<string, unknown>[]; selected: unknown[]; select: (values: unknown[]) => void;
  } = $props();
  const choices = $derived.by(() => {
    const value = String(widget.options?.value ?? Object.keys(rows[0] ?? {})[0]);
    const label = String(widget.options?.label ?? value);
    const unique = new Map<unknown, string>();
    for (const row of rows) {
      const key = row[value];
      if (key != null && typeof key !== 'object') unique.set(key, display(row[label] ?? key));
    }
    return [...unique];
  });
</script>

{#if widget.type === 'list'}
  <select disabled={locked} multiple aria-label={widget.title} size={Math.min(10, Math.max(3, choices.length))}
    onchange={e => select(Array.from(e.currentTarget.selectedOptions, option => choices[option.index][0]))}>
    {#each choices as [value, label]}<option selected={selected.includes(value)}>{label}</option>{/each}
  </select>
  <button disabled={locked} class="text-button" type="button" onclick={() => select([])}>選択を解除</button>
{:else}
  <select disabled={locked} aria-label={widget.title} onchange={e => select(e.currentTarget.selectedIndex ? [choices[e.currentTarget.selectedIndex - 1][0]] : [])}>
    <option selected={!selected.length}>すべて</option>
    {#each choices as [value, label]}<option selected={selected.includes(value)}>{label}</option>{/each}
  </select>
{/if}
{#if !choices.length}<small>選択肢がありません。項目の識別子を確認してください。</small>{/if}

<style>
  select[multiple] { height: auto; }
  option { padding: 4px; }
</style>
