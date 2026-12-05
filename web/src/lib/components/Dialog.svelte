<script lang="ts">
  import { X } from '$lib/icons';
  import type { Snippet } from 'svelte';
  import Button from './ui/button/button.svelte';

  let { title, description = '', close, children, wide = false, closeLabel }: {
    title: string; description?: string; close: () => void; children: Snippet; wide?: boolean; closeLabel?: string;
  } = $props();
  let dialog: HTMLDialogElement;
  const titleID = $props.id();
  $effect(() => { dialog.showModal(); });
</script>

<dialog bind:this={dialog} aria-labelledby={titleID} class:wide onclose={close}>
  <header class="dialog-header">
    <div><h2 id={titleID}>{title}</h2>{#if description}<p>{description}</p>{/if}</div>
    <Button variant="ghost" size={closeLabel ? 'sm' : 'icon'} aria-label={closeLabel ?? '閉じる'} onclick={() => dialog.close()}>
      <X size={19} />{closeLabel}
    </Button>
  </header>
  <div class="dialog-body">{@render children()}</div>
</dialog>
