<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, formatDate, type Collection, type Notify } from '../api';
  import Button from './ui/button/button.svelte';

  type Tool = {name: string; description: string; permission: string};
  type Token = {id: string; label: string; tools: string[]; collections: string[]};
  type Entry = {at: string; credential: string; tool: string; status: number};
  type Settings = {enabled: boolean; maxItems: number; disabledTools: string[]};
  let { notify, collections }: {notify: Notify; collections: Collection[]} = $props();
  let settings = $state<Settings>({enabled: false, maxItems: 50, disabledTools: []});
  let tools = $state<Tool[]>([]);
  let tokens = $state<Token[]>([]);
  let log = $state<Entry[]>([]);
  let label = $state('');
  let selected = $state<string[]>([]);
  let editing = $state('');
  let editor = $state<HTMLFormElement>();
  const all = $derived(selected.includes('*'));
  const missing = $derived(selected.filter(slug => slug !== '*' && !collections.some(c => c.slug === slug)));

  function openEditor(item?: Token) {
    editing = item?.id ?? '';
    label = item?.label ?? '';
    selected = item ? [...item.collections] : [];
    grants = item ? [...item.tools] : tools.filter(tool => tool.permission === 'read').map(tool => tool.name);
    if (item) { token = ''; editor?.scrollIntoView({ block: 'center' }); }
  }

  async function saveToken() {
    const input = {label, tools: grants, collections: selected};
    if (editing) {
      if (!confirm('このトークンを使用中の接続すべてに新しい権限が適用されます。変更を保存しますか？')) return;
      await api('/mcp/tokens/' + editing, 'PUT', input);
      notify('トークンの権限を変更しました');
    } else {
      token = (await api<{token: string}>('/mcp/tokens', 'POST', input)).token;
    }
    openEditor();
    await load();
  }
  let grants = $state<string[]>([]);
  let token = $state('');
  let error = $state('');
  let busy = $state(false);
  let loaded = $state(false);
  let endpoint = $state('');
  const snippet = $derived('[mcp_servers.information_hub]\nurl = "' + endpoint + '"\nbearer_token_env_var = "INFORMATION_HUB_MCP_TOKEN"');

  async function load(initial = false) {
    const result = await api<{settings: Settings; tools: Tool[]; tokens: Token[]; log: Entry[]}>('/mcp');
    settings = result.settings;
    tools = result.tools;
    tokens = result.tokens;
    log = result.log;
    if (initial) grants = tools.filter(tool => tool.permission === 'read').map(tool => tool.name);
    loaded = true;
  }

  async function act(work: () => Promise<void>) {
    busy = true;
    error = '';
    try { await work(); } catch (err) { error = errorMessage(err); } finally { busy = false; }
  }

  function toggle(name: string, values: string[], checked: boolean) {
    return checked ? [...values, name] : values.filter(value => name !== value);
  }

  onMount(() => {
    endpoint = location.origin + '/mcp';
    void act(() => load(true));
  });
</script>

<section class="panel settings-card">
  <div class="form-stack">
    <h2>MCP Server</h2>
    <label>エンドポイント<input value={endpoint} readonly /></label>
    <div><Button variant="outline" onclick={() => act(async () => { await navigator.clipboard.writeText(endpoint); notify('URL をコピーしました'); })}>URL をコピー</Button></div>
    <details><summary>Codex の接続設定例</summary><pre>{snippet}</pre>
      <Button variant="outline" onclick={() => act(async () => { await navigator.clipboard.writeText(snippet); notify('設定をコピーしました'); })}>設定をコピー</Button>
    </details>
    {#if error}<p class="error-box" role="alert">{error}</p>{/if}
    {#if loaded}
      <form class="form-stack" onsubmit={(e) => { e.preventDefault(); void act(async () => { await api('/mcp', 'PUT', settings); notify('MCP 設定を保存しました'); }); }}>
        <label><input type="checkbox" bind:checked={settings.enabled} /> MCP Server を有効にする</label>
        <label>ページの最大取得件数<input type="number" bind:value={settings.maxItems} min="1" max="100" required /></label>
        <details><summary>サーバー全体で有効にするツール</summary>
          {#each tools as tool (tool.name)}
            <label class="check-label" title={tool.description}><input type="checkbox" checked={!settings.disabledTools.includes(tool.name)} onchange={(e) => settings.disabledTools = toggle(tool.name, settings.disabledTools, !e.currentTarget.checked)} /> {tool.name} · {tool.permission}</label>
          {/each}
        </details>
        <div><Button type="submit" disabled={busy}>保存</Button></div>
      </form>

      <form class="form-stack" bind:this={editor} onsubmit={e => { e.preventDefault(); void act(saveToken); }}>
        <h3>{editing ? '接続トークンを編集' : '接続トークンを発行'}</h3>
        <label>名前<input bind:value={label} required maxlength="120" /></label>
        <fieldset class="form-stack"><legend>許可するコレクション</legend>
          <label class="check-label"><input type="checkbox" checked={all} onchange={e => selected = e.currentTarget.checked ? ['*'] : []} />すべて（今後追加するコレクションも含む）</label>
          <div class="collection-options">
            {#each collections as item (item.slug)}
              <label class="check-label"><input type="checkbox" disabled={all} checked={all || selected.includes(item.slug)} onchange={e => selected = toggle(item.slug, selected, e.currentTarget.checked)} />{item.name}（{item.slug}）</label>
            {/each}
            {#each missing as slug}<label class="check-label"><input type="checkbox" checked onchange={() => selected = toggle(slug, selected, false)} />{slug}（削除済み・選択を解除してください）</label>{/each}
          </div>
        </fieldset>
        <details><summary>トークンに許可するツール（{grants.length} 件）</summary>
          {#each tools as tool (tool.name)}
            <label class="check-label" title={tool.description}><input type="checkbox" checked={grants.includes(tool.name)} onchange={(e) => grants = toggle(tool.name, grants, e.currentTarget.checked)} /> {tool.name} · {tool.permission}</label>
          {/each}
        </details>
        <div><Button type="submit" disabled={busy || !grants.length || !selected.length || !!missing.length}>{editing ? '変更を保存' : '発行'}</Button>
          {#if editing}<Button variant="outline" disabled={busy} onclick={() => openEditor()}>キャンセル</Button>{/if}</div>
      </form>
      {#if token}
        <label>発行したトークン（この画面でのみ表示）<input value={token} readonly /></label>
        <div><Button variant="outline" onclick={() => act(async () => { await navigator.clipboard.writeText(token); notify('トークンをコピーしました'); })}>コピー</Button>
        <Button variant="outline" onclick={() => token = ''}>閉じる</Button></div>
      {/if}
      <h3>発行済みトークン</h3>
      {#each tokens as item (item.id)}
        <div class="list-row"><div class="row-main"><strong>{item.label}</strong><small>{item.id} · {item.collections.join(', ')}</small><small>{item.tools.join(', ')}</small></div>
          <Button variant="outline" disabled={busy} onclick={() => openEditor(item)}>編集</Button>
          <Button variant="outline" disabled={busy} onclick={() => { if (confirm('このトークンを失効しますか？')) void act(async () => { await api('/mcp/tokens/' + item.id, 'DELETE'); if (editing === item.id) openEditor(); token = ''; await load(); }); }}>失効</Button>
        </div>
      {:else}<p>発行済みのトークンはありません。</p>{/each}
      <details><summary>直近50件の実行ログ</summary>
        <Button variant="outline" disabled={busy} onclick={() => act(() => load())}>更新</Button>
        <ul>{#each log as entry}<li>{formatDate(entry.at)} · {entry.tool} · {entry.status} · {entry.credential}</li>{:else}<li>実行履歴はありません。</li>{/each}</ul>
      </details>
    {/if}
  </div>
</section>

<style>
  .form-stack, .list-row, .row-main, details, label, fieldset, pre, input { min-width:0; max-width:100%; box-sizing:border-box; }
  .form-stack { grid-template-columns:minmax(0,1fr); }
  .settings-card { overflow-wrap:anywhere; }
  .row-main :is(strong,small), pre { white-space:pre-wrap; overflow-wrap:anywhere; }
  .list-row { flex-wrap:wrap; align-items:flex-start; height:auto; }
  .list-row .row-main { flex:1 1 240px; }
  .check-label input {flex:none;}
  input:not([type=checkbox]) {width:100%;}
  @media(max-width:560px){.list-row .row-main{flex-basis:100%}}

  .collection-options { display: grid; gap: 8px; max-height: 220px; overflow: auto; }
</style>
