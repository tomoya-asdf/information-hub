<script lang="ts">
  import { errorMessage, pretty } from '$lib/api';
  import Dialog from './Dialog.svelte';
  import Button from './ui/button/button.svelte';
  let { title, description = '', initial, close, submit, label = '保存' }: {
    title: string; description?: string; initial: unknown; close: () => void; submit: (value: string) => Promise<void>; label?: string;
  } = $props();
  let raw = $state('');
  let busy = $state(false);
  let problem = $state('');
  $effect(() => { raw = typeof initial === 'string' ? initial : pretty(initial); });
  async function save(event: SubmitEvent) {
    event.preventDefault(); busy = true; problem = '';
    try { await submit(raw); close(); } catch (e) { problem = errorMessage(e); } finally { busy = false; }
  }
</script>

<Dialog {title} {description} {close} wide>
  <form onsubmit={save} class="form-stack">
    <label>JSON<textarea class="code-input" rows="15" bind:value={raw} spellcheck="false" required></textarea></label>
    {#if problem}<p class="error-box" role="alert">{problem}</p>{/if}
    <div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button type="submit" disabled={busy}>{label}</Button></div>
  </form>
</Dialog>
