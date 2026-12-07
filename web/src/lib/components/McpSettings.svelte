<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, formatDate, type Notify } from '../api';
  import Button from './ui/button/button.svelte';

  type Tool = {name: string; description: string; permission: string};
  type Token = {id: string; label: string; tools: string[]; collections: string[]};
  type Entry = {at: string; credential: string; tool: string; status: number};
  type Settings = {enabled: boolean; maxItems: number; disabledTools: string[]};
  let { notify }: {notify: Notify} = $props();
  let settings = $state<Settings>({enabled: false, maxItems: 50, disabledTools: []});
  let tools = $state<Tool[]>([]);
  let tokens = $state<Token[]>([]);
  let log = $state<Entry[]>([]);
  let label = $state('');
  let collections = $state('');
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
            <label title={tool.description}><input type="checkbox" checked={!settings.disabledTools.includes(tool.name)} onchange={(e) => settings.disabledTools = toggle(tool.name, settings.disabledTools, !e.currentTarget.checked)} /> {tool.name} · {tool.permission}</label>
          {/each}
        </details>
        <div><Button type="submit" disabled={busy}>保存</Button></div>
      </form>

      <form class="form-stack" onsubmit={(e) => { e.preventDefault(); void act(async () => {
        const result = await api<{token: string}>('/mcp/tokens', 'POST', {label, tools: grants, collections: [...new Set(collections.split(',').map(value => value.trim()).filter(Boolean))]});
        token = result.token;
        label = '';
        await load();
      }); }}>
        <h3>接続トークンを発行</h3>
        <label>名前<input bind:value={label} required maxlength="80" /></label>
        <label>許可するコレクション<input bind:value={collections} required placeholder="iphone-events, inbox" /><small>識別子をカンマで区切ります。全コレクションへのアクセスは * を指定します。</small></label>
        <details><summary>トークンに許可するツール</summary>
          {#each tools as tool (tool.name)}
            <label title={tool.description}><input type="checkbox" checked={grants.includes(tool.name)} onchange={(e) => grants = toggle(tool.name, grants, e.currentTarget.checked)} /> {tool.name} · {tool.permission}</label>
          {/each}
        </details>
        <div><Button type="submit" disabled={busy || !grants.length}>発行</Button></div>
      </form>
      {#if token}
        <label>発行したトークン（この画面でのみ表示）<input value={token} readonly /></label>
        <div><Button variant="outline" onclick={() => act(async () => { await navigator.clipboard.writeText(token); notify('トークンをコピーしました'); })}>コピー</Button>
        <Button variant="outline" onclick={() => token = ''}>閉じる</Button></div>
      {/if}
      <h3>発行済みトークン</h3>
      {#each tokens as item (item.id)}
        <div class="list-row"><div class="row-main"><strong>{item.label}</strong><small>{item.id} · {item.collections.join(', ')}</small><small>{item.tools.join(', ')}</small></div>
          <Button variant="outline" disabled={busy} onclick={() => { if (confirm('このトークンを失効しますか？')) void act(async () => { await api('/mcp/tokens/' + item.id, 'DELETE'); token = ''; await load(); }); }}>失効</Button>
        </div>
      {:else}<p>発行済みのトークンはありません。</p>{/each}
      <details><summary>直近50件の実行ログ</summary>
        <Button variant="outline" disabled={busy} onclick={() => act(() => load())}>更新</Button>
        <ul>{#each log as entry}<li>{formatDate(entry.at)} · {entry.tool} · {entry.status} · {entry.credential}</li>{:else}<li>実行履歴はありません。</li>{/each}</ul>
      </details>
    {/if}
  </div>
</section>
