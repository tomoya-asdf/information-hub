<script lang="ts">
  import type { Collection, RecordItem } from '$lib/api';
  import Dialog from './Dialog.svelte';
  import RecordForm from './RecordForm.svelte';

  let { collection, record, close, saved }: { collection: Collection; record?: RecordItem; close: () => void; saved: () => void | Promise<void> } = $props();
</script>

<Dialog title={record ? 'レコードを編集' : 'レコードを追加'} description={collection.name} {close}>
  <RecordForm {collection} {record} {close} {saved} />
</Dialog>
