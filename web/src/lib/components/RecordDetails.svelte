<script lang="ts">
  import { pretty } from '$lib/api';
  import Dialog from './Dialog.svelte';

  let { data, recordID, close }: { data: Record<string, unknown>; recordID?: string; close: () => void } = $props();
</script>

<Dialog title={recordID ? 'レコードの詳細' : '行の詳細'} description={recordID} {close} closeLabel="閉じる" wide>
  <pre>{pretty(data)}</pre>
</Dialog>
