<script lang="ts">
  import { createTable, getCoreRowModel, getSortedRowModel, type ColumnDef, type SortingState } from '@tanstack/table-core';
  import { ArrowDown, ArrowUp, ChevronsUpDown, Table2 } from '$lib/icons';
  import { display, type Collection, type RecordItem } from '$lib/api';
  import type { Snippet } from 'svelte';
  import { SvelteMap } from 'svelte/reactivity';
  import Button from './ui/button/button.svelte';
  import { attachment, imageFile, urlFor } from '$lib/attachments';
  import RecordDetails from './RecordDetails.svelte';

  type TableRow = Record<string, unknown>;
  let { timestamps=[], timezone, collections, rows, columns, onSelect, rowActions, getRecord, emptyText = 'レコードがありません' }: {
    timestamps?:string[];timezone?:string;collections?: Collection[]; rows: TableRow[]; columns: { id: string; label: string }[];
    onSelect?: (item: RecordItem) => void; rowActions?: Snippet<[TableRow]>; getRecord?: (row: TableRow) => RecordItem | undefined;
    emptyText?: string;
  } = $props();
  function formatCell(field:string, value:unknown) {
    if(timestamps.includes(field)&&typeof value==='string'&&Number.isFinite(Date.parse(value))){
      try { return new Intl.DateTimeFormat('ja-JP',{timeZone:timezone,dateStyle:'short',timeStyle:'medium'}).format(new Date(value)) }
      catch {return display(value)}
    }
    return display(value);
  }
  let sorting = $state<SortingState>([]);
  let details = $state.raw<{ row: TableRow; record?: RecordItem }>();
  const widths = new SvelteMap<string, number>();
  const minWidth = 72;
  const defaultWidth = 150;
  const actionsWidth = 166;
  const detailsWidth = $derived(onSelect?140:72);
  const tableWidth = $derived(widths.size
    ? columns.reduce((total, { id }) => total + (widths.get(id) ?? defaultWidth), detailsWidth + (rowActions ? actionsWidth : 0))
    : undefined);
  let drag: { pointerId: number; id: string; startX: number; width: number } | undefined;

  const table = $derived.by(() => {
    const definitions: ColumnDef<TableRow>[] = columns.map(({ id, label }) => ({ id, header: label, accessorFn: (row) => row[id] }));
    const instance = createTable({
      data: rows, columns: definitions, state: { sorting },
      onStateChange: () => {}, renderFallbackValue: null,
      getCoreRowModel: getCoreRowModel(), getSortedRowModel: getSortedRowModel(),
      onSortingChange: (update) => { sorting = typeof update === 'function' ? update(sorting) : update; },
    });
    instance.setOptions((options) => ({ ...options, state: { ...instance.initialState, sorting } }));
    return instance;
  });

  function openDetails(row: TableRow, trigger: HTMLElement | null) {
    trigger?.focus({ preventScroll: true });
    details = { row, record: getRecord?.(row) };
  }

  function openRowDetails(event: MouseEvent & { currentTarget: HTMLTableRowElement }, row: TableRow) {
    if (event.target instanceof Element && event.target.closest('a, button, input, label, select, textarea')) return;
    openDetails(row, event.currentTarget.querySelector('.details-button'));
  }

  function measureColumns(handle: HTMLButtonElement) {
    if (widths.size) return;
    for (const cell of handle.closest('tr')!.querySelectorAll<HTMLElement>('[data-column]')) {
      widths.set(cell.dataset.column!, cell.getBoundingClientRect().width);
    }
  }

  function startResize(event: PointerEvent & { currentTarget: HTMLButtonElement }, id: string) {
    if (event.button !== 0 || !event.isPrimary) return;
    const handle = event.currentTarget;
    event.preventDefault();
    measureColumns(handle);
    handle.setPointerCapture(event.pointerId);
    drag = { pointerId: event.pointerId, id, startX: event.clientX, width: widths.get(id) ?? defaultWidth };
  }

  function resize(event: PointerEvent) {
    if (drag?.pointerId !== event.pointerId) return;
    widths.set(drag.id, Math.max(minWidth, drag.width + event.clientX - drag.startX));
  }

  function stopResize(event: PointerEvent) {
    if (drag?.pointerId === event.pointerId) drag = undefined;
  }

  function resizeWithKeyboard(event: KeyboardEvent & { currentTarget: HTMLButtonElement }, id: string) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    measureColumns(event.currentTarget);
    const change = event.key === 'ArrowRight' ? 16 : -16;
    widths.set(id, Math.max(minWidth, (widths.get(id) ?? defaultWidth) + change));
  }
</script>

{#if rows.length === 0}
  <div class="table-empty"><Table2 size={24} /><span>{emptyText}</span></div>
{:else}
  <div class="table-scroll">
    <table class:resized={tableWidth !== undefined} style:width={tableWidth === undefined ? undefined : `${tableWidth}px`}>
      <colgroup>
        {#if rowActions}<col style:width={`${actionsWidth}px`} />{/if}
        {#each columns as { id } (id)}<col style:width={tableWidth === undefined ? undefined : `${widths.get(id) ?? defaultWidth}px`} />{/each}
        <col style:width={`${detailsWidth}px`} />
      </colgroup>
      <thead><tr>
        {#if rowActions}<th scope="col">操作</th>{/if}
        {#each table.getFlatHeaders() as header (header.id)}<th scope="col" data-column={header.column.id} aria-sort={header.column.getIsSorted() === 'asc' ? 'ascending' : header.column.getIsSorted() === 'desc' ? 'descending' : 'none'}>
          <button type="button" class="sort-label" onclick={header.column.getToggleSortingHandler()}><span>{header.column.columnDef.header}</span>
            {#if header.column.getIsSorted() === 'asc'}<ArrowUp size={13} />{:else if header.column.getIsSorted() === 'desc'}<ArrowDown size={13} />{:else}<ChevronsUpDown size={13} />{/if}
          </button>
          <button type="button" class="resize-handle" aria-label={`${header.column.columnDef.header}の列幅を調整`}
            onpointerdown={(event) => startResize(event, header.column.id)} onpointermove={resize}
            onpointerup={stopResize} onpointercancel={stopResize} onlostpointercapture={stopResize}
            onkeydown={(event) => resizeWithKeyboard(event, header.column.id)}></button>
        </th>{/each}
        <th scope="col" class="details-column">詳細</th>
      </tr></thead>
      <tbody>{#each table.getRowModel().rows as row (row.id)}<tr ondblclick={(event) => openRowDetails(event, row.original)}>
        {#if rowActions}<td>{@render rowActions(row.original)}</td>{/if}
        {#each row.getVisibleCells() as cell (cell.id)}
          {@const file=attachment(cell.getValue())}
          <td title={file?.name ?? display(cell.getValue())}>
            {#if file}
              <a download={file.name} href={urlFor(file)}>{#if imageFile(file)}<img loading="lazy" src={urlFor(file)+'?preview=1'} alt={file.name} style="width:56px;height:46px;object-fit:cover;border-radius:6px"/>{:else}↓ {file.name}{/if}</a>
            {:else}{formatCell(cell.column.id,cell.getValue())}{/if}
          </td>
        {/each}
        <td class="details-column">{#if onSelect && getRecord?.(row.original)}<Button variant="ghost" size="sm" onclick={()=>onSelect?.(getRecord!(row.original)!)}>選択</Button>{/if}<Button variant="outline" size="sm" class="details-button" onclick={(event) => openDetails(row.original, event.currentTarget)}>詳細</Button></td>
      </tr>{/each}</tbody>
    </table>
  </div>
{/if}

{#if details}
  {@const item = details.record}
  <RecordDetails {collections} collection={item?.collection} data={item?.data ?? details.row} recordID={item?.id} close={() => details = undefined} />
{/if}
