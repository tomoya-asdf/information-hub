<script lang="ts">
  import { createTable, getCoreRowModel, getSortedRowModel, type ColumnDef, type SortingState } from '@tanstack/table-core';
  import { ArrowDown, ArrowUp, ChevronsUpDown, Table2 } from '$lib/icons';
  import { display } from '$lib/api';
  import type { Snippet } from 'svelte';
  let { rows, columns, rowActions, emptyText = 'レコードがありません' }: {
    rows: Record<string, unknown>[]; columns: { id: string; label: string }[];
    rowActions?: Snippet<[Record<string, unknown>]>; emptyText?: string;
  } = $props();
  let sorting = $state<SortingState>([]);
  const table = $derived.by(() => {
    const definitions: ColumnDef<Record<string, unknown>>[] = columns.map(({ id, label }) => ({ id, header: label, accessorFn: (row) => row[id] }));
    const instance = createTable({
      data: rows, columns: definitions, state: { sorting },
      onStateChange: () => {}, renderFallbackValue: null,
      getCoreRowModel: getCoreRowModel(), getSortedRowModel: getSortedRowModel(),
      onSortingChange: (update) => { sorting = typeof update === 'function' ? update(sorting) : update; },
    });
    instance.setOptions((options) => ({ ...options, state: { ...instance.initialState, sorting } }));
    return instance;
  });
</script>

{#if rows.length === 0}
  <div class="table-empty"><Table2 size={24} /><span>{emptyText}</span></div>
{:else}
  <div class="table-scroll">
    <table>
      <thead>{#each table.getHeaderGroups() as group (group.id)}<tr>
        {#each group.headers as header (header.id)}<th scope="col" aria-sort={header.column.getIsSorted() === 'asc' ? 'ascending' : header.column.getIsSorted() === 'desc' ? 'descending' : 'none'}>
          <button class="sort-label" onclick={header.column.getToggleSortingHandler()}>{header.column.columnDef.header}
            {#if header.column.getIsSorted() === 'asc'}<ArrowUp size={13} />{:else if header.column.getIsSorted() === 'desc'}<ArrowDown size={13} />{:else}<ChevronsUpDown size={13} />{/if}
          </button>
        </th>{/each}
        {#if rowActions}<th scope="col" class="actions-column">操作</th>{/if}
      </tr>{/each}</thead>
      <tbody>{#each table.getRowModel().rows as row (row.id)}<tr>
        {#each row.getVisibleCells() as cell (cell.id)}<td title={display(cell.getValue())}>{display(cell.getValue())}</td>{/each}
        {#if rowActions}<td>{@render rowActions(row.original)}</td>{/if}
      </tr>{/each}</tbody>
    </table>
  </div>
{/if}
