<script lang="ts">
  import { ArrowDownToLine, ClipboardList, Copy, Database, ExternalLink, KeyRound, Palette, Plus, Trash2, Upload, UsersRound, Webhook as HookIcon, Workflow } from '$lib/icons';
  import { api, errorMessage, formatDate, type ApiKey, type Audit, type Collection, type Delivery, type Notify, type User, type Webhook } from '$lib/api';
  import { colorModes, type ColorMode } from '$lib/theme';
  import Button from './ui/button/button.svelte';
  import Dialog from './Dialog.svelte';
  import DataTable from './DataTable.svelte';
  import SourceSettings from './SourceSettings.svelte';
  import McpSettings from './McpSettings.svelte';

  let { user, collections, changed, notify, colorMode, changeColorMode }: {
    user: User; collections: Collection[]; changed: () => Promise<void>; notify: Notify;
    colorMode: ColorMode; changeColorMode: (mode: ColorMode) => void;
  } = $props();
  const admin = $derived(user.role === 'admin');
  const tabs = [{ id: 'appearance', name: '外観', icon: Palette }, { id: 'keys', name: 'API キー', icon: KeyRound }, { id: 'n8n', name: 'n8n', icon: Workflow }, { id: 'hooks', name: 'Webhook', icon: HookIcon }, { id: 'sources', name: '外部データ', icon: Database }, { id: 'data', name: 'Import / Export', icon: Database }, { id: 'users', name: 'ユーザー', icon: UsersRound }, { id: 'audit', name: '監査ログ', icon: ClipboardList }, { id: 'mcp', name: 'MCP Server', icon: KeyRound }];
  let tab = $state('keys');
  let keys = $state<ApiKey[]>([]);
  let hooks = $state<Webhook[]>([]);
  let deliveries = $state<Delivery[]>([]);
  let users = $state<User[]>([]);
  let audits = $state<Audit[]>([]);
  let secret = $state('');
  let modal = $state('');
  let name = $state('');
  let url = $state('');
  let n8nUrl = $state('');
  let n8nKey = $state('');
  let collection = $state('');
  let role = $state('viewer');
  let email = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);
  let upload = $state<FileList>();
  const exportTypes = { collections: 'コレクション定義', queries: 'クエリ', pages: 'ダッシュボード', templates: 'テンプレート', settings: '連携先' };
  let sections = $state(Object.keys(exportTypes));
  let includeData = $state(false);
  const exportURL = $derived('/api/v1/export?' + new URLSearchParams([
    ...sections.map(section => ['section', section]),
    ['data', String(sections.includes('collections') && includeData)],
  ]));
  let replace = $state(false);
  let target = $state<{ id: string; label: string }>();

  async function load(id: string) {
    if (id === 'keys') keys = await api('/api-keys');
    if (id === 'hooks') [hooks, deliveries] = await Promise.all([api<Webhook[]>('/webhooks'), api<Delivery[]>('/webhook-deliveries')]);
    if (id === 'users') users = await api('/users');
    if (id === 'audit') audits = await api('/audit?limit=100');
    if (id === 'n8n') n8nUrl = (await api<{ n8nUrl: string }>('/integrations/n8n')).n8nUrl;
  }
  $effect(() => { const current = tab; error = ''; secret = ''; load(current).catch((e) => error = errorMessage(e)); });

  async function act(task: () => Promise<void>) {
    busy = true; error = '';
    try { await task(); } catch (e) { error = errorMessage(e); } finally { busy = false; }
  }
  function close() { modal = ''; error = ''; password = ''; }
  function open(kind: string) { name = ''; email = ''; url = ''; role = 'viewer'; collection = ''; password = ''; target = undefined; error = ''; modal = kind; }
  function remove(id: string, label: string) { target = { id, label }; modal = 'delete'; error = ''; }
  function create(e: SubmitEvent) {
    e.preventDefault();
    void act(async () => {
      if (modal === 'key') { const response = await api<ApiKey>('/api-keys', 'POST', { name, role }); secret = response.token ?? ''; }
      if (modal === 'hook') { const response = await api<Webhook>('/webhooks', 'POST', { name, url, collection }); secret = response.secret ?? ''; }
      if (modal === 'user') await api('/users', 'POST', { email, password, role });
      if (modal === 'edit-user') await api(`/users/${target?.id}`, 'PUT', { password, role });
      close(); await load(tab); notify('設定を保存しました');
    });
  }
  function submitImport(e: SubmitEvent) {
    e.preventDefault();
    if (upload?.[0]) modal = 'import';
  }
</script>

<div class="page-heading">
  <div>
    <p class="breadcrumb">ワークスペース</p>
    <h1>設定</h1>
    <p>外観、アクセス権、外部連携、ワークスペースデータを管理します。</p>
  </div>
  <a class="button button-outline" href="/api/v1/openapi.yaml" target="_blank" rel="noreferrer">OpenAPI <ExternalLink size={15} /></a>
</div>
<nav class="tabs" aria-label="設定のカテゴリ">{#each (admin ? tabs : tabs.slice(0, 2)) as item (item.id)}{@const Icon = item.icon}<button class:active={tab === item.id} aria-current={tab === item.id ? 'page' : undefined} onclick={() => { tab = item.id; n8nKey = ''; }}><Icon size={16} />{item.name}</button>{/each}</nav>
{#if error && !modal}<p class="error-box" role="alert">{error}</p>{/if}
{#if secret}<div class="notice"><KeyRound size={19} /><div><strong>{tab === 'hooks' ? 'Webhook の署名シークレット' : '作成した API キー'}</strong><code>{secret}</code><p>この画面でコピーして保管してください。</p></div><Button variant="outline" size="icon" aria-label="コピー" onclick={() => act(async () => { await navigator.clipboard.writeText(secret); notify('コピーしました'); })}><Copy size={16} /></Button></div>{/if}

{#if tab === 'appearance'}
  <section class="panel settings-card form-stack">
    <h2>外観</h2>
    <label>カラーモード
      <select value={colorMode} onchange={(event) => changeColorMode(event.currentTarget.value as ColorMode)}>
        {#each Object.entries(colorModes) as [mode, label] (mode)}<option value={mode}>{label}</option>{/each}
      </select>
    </label>
    <p>このブラウザに保存します。</p>
  </section>
{:else if tab === 'sources' && admin}
  <SourceSettings {notify} />
{:else if tab === 'mcp' && admin}
  <McpSettings {collections} {notify} />
{:else if tab === 'keys'}
  <section class="panel"><div class="panel-header"><div><h2>API キー</h2><p>外部サービスでは Authorization: Bearer ヘッダーに指定します。</p></div><Button onclick={() => open('key')}><Plus size={16} />API キーを作成</Button></div>
    {#each keys as k (k.id)}<div class="list-row"><span class="icon-tile"><KeyRound size={18} /></span><div class="row-main"><strong>{k.name}</strong><small>{k.role} · {formatDate(k.createdAt)}</small></div><Button variant="ghost" size="icon" aria-label={`${k.name} を失効`} onclick={() => remove(k.id, k.name)}><Trash2 size={16} /></Button></div>{:else}<div class="table-empty">API キーがありません</div>{/each}
  </section>
{:else if tab === 'n8n'}
  <section class="panel settings-card"><div class="form-stack"><div><h2>n8n 接続</h2><p>ワークフローを送信するには、Information Hub から接続できる外部 n8n の HTTPS オリジンを指定します。</p></div>
    <form class="form-stack" onsubmit={(e) => { e.preventDefault(); void act(async () => { await api('/integrations/n8n', 'PUT', { n8nUrl }); notify('n8n の接続先を保存しました'); }); }}><label>n8n の URL<input type="url" bind:value={n8nUrl} placeholder="https://n8n.example.com" /></label><div><Button type="submit" disabled={busy}>接続先を保存</Button></div></form>
    <form class="form-stack" onsubmit={(e) => { e.preventDefault(); void act(async () => { try { await api('/integrations/n8n/test', 'POST', { apiKey: n8nKey }); notify('n8n に接続できました'); } finally { n8nKey = ''; } }); }}>
      <label>n8n API キー<input type="password" bind:value={n8nKey} autocomplete="off" required /><small>接続テストのリクエストにのみ使用します。</small></label><div><Button variant="outline" type="submit" disabled={busy}>接続をテスト</Button></div>
    </form>
    <a class="card-link" href="#templates">ワークフローテンプレートを開く <ExternalLink size={15} /></a>
  </div></section>
{:else if tab === 'hooks'}
  <section class="panel"><div class="panel-header"><div><h2>Webhook</h2><p>レコードの変更を署名付きの HTTP リクエストで送信します。</p></div><Button onclick={() => open('hook')}><Plus size={16} />Webhook を追加</Button></div>
    {#each hooks as h (h.id)}<div class="list-row"><span class="icon-tile"><HookIcon size={18} /></span><div class="row-main"><strong>{h.name}</strong><small>{h.collection || 'すべてのコレクション'} · {h.url}</small></div><Button variant="ghost" size="icon" aria-label={`${h.name} を削除`} onclick={() => remove(h.id, h.name)}><Trash2 size={16} /></Button></div>{:else}<div class="table-empty">Webhook がありません</div>{/each}
  </section>
  <section class="panel result-panel"><div class="panel-header"><div><h2>最近の配信</h2></div><Button variant="outline" size="sm" onclick={() => act(() => load('hooks'))}>更新</Button></div><DataTable rows={deliveries} columns={[{ id: 'eventId', label: 'イベント' }, { id: 'webhookId', label: 'Webhook' }, { id: 'state', label: '状態' }, { id: 'attempts', label: '試行回数' }, { id: 'error', label: 'エラー' }]} emptyText="配信履歴がありません" /></section>
{:else if tab === 'data'}
  <div class="settings-grid"><section class="panel settings-card form-stack"><h2>Export</h2>
    <p>JSON に保存する項目を選択してください。個別に Import する場合は、参照先のコレクションやクエリを先に用意してください。</p>
    <label class="check-label"><input type="checkbox" checked={sections.length === Object.keys(exportTypes).length} onchange={e => sections = e.currentTarget.checked ? Object.keys(exportTypes) : []} />すべて選択</label>
    {#each Object.entries(exportTypes) as [key, title]}
      <label class="check-label"><input type="checkbox" value={key} bind:group={sections} />{title}</label>
    {/each}
    <label class="check-label"><input type="checkbox" disabled={!sections.includes('collections')} bind:checked={includeData} />レコードデータを含める</label>
    {#if sections.length}<a class="button button-outline" href={exportURL} download><ArrowDownToLine size={16} />JSON をダウンロード</a>
    {:else}<small>出力する項目を選択してください。</small>{/if}
  </section>
    <section class="panel settings-card"><form class="form-stack" onsubmit={submitImport}><h2>Import</h2><p>Information Hub の JSON を読み込みます。</p><label>JSON ファイル<input type="file" accept=".json,application/json" bind:files={upload} required /></label><label class="check-label"><input type="checkbox" bind:checked={replace} />一致する識別子を上書き</label><Button type="submit" disabled={busy}><Upload size={16} />ファイルを読み込む</Button></form></section></div>
{:else if tab === 'users'}
  <section class="panel"><div class="panel-header"><div><h2>ユーザーと権限</h2><p>管理者、編集者、閲覧者のアクセスを管理します。</p></div><Button onclick={() => open('user')}><Plus size={16} />ユーザーを追加</Button></div>
    {#each users as item (item.id)}<div class="list-row"><span class="icon-tile"><UsersRound size={18} /></span><div class="row-main"><strong>{item.email}</strong><small>{item.role}</small></div><Button variant="outline" size="sm" onclick={() => { open('edit-user'); target = { id: item.id, label: item.email }; role = item.role; }}>変更</Button><Button variant="ghost" size="icon" disabled={item.id === user.id} aria-label={`${item.email} を削除`} onclick={() => remove(item.id, item.email)}><Trash2 size={16} /></Button></div>{/each}
  </section>
{:else if tab === 'audit'}
  <section class="panel"><div class="panel-header"><div><h2>最近の監査ログ</h2><p>レコード、設定、権限への変更を表示します。</p></div><Button variant="outline" size="sm" onclick={() => act(() => load('audit'))}>更新</Button></div><DataTable rows={audits.map((item) => ({ ...item, created_at: formatDate(item.created_at) }))} columns={[{ id: 'created_at', label: '日時' }, { id: 'actor', label: '実行者' }, { id: 'action', label: '操作' }, { id: 'target', label: '対象' }]} emptyText="監査ログがありません" /></section>
{/if}

{#if modal === 'delete' && target}
  <Dialog title={tab === 'keys' ? 'API キーを失効' : '項目を削除'} {close}><p>「{target.label}」を{tab === 'keys' ? '失効' : '削除'}します。</p>{#if error}<p class="error-box" role="alert">{error}</p>{/if}<div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button variant="danger" disabled={busy} onclick={() => act(async () => { await api(`/${tab === 'keys' ? 'api-keys' : tab === 'hooks' ? 'webhooks' : 'users'}/${target?.id}`, 'DELETE'); close(); await load(tab); notify('変更を保存しました'); })}>実行</Button></div></Dialog>
{:else if modal === 'import'}
  <Dialog title="Import を実行" {close}><p>{upload?.[0]?.name} を読み込みます。{replace ? '一致する識別子はファイルの内容で更新されます。' : '既存データとの競合がある場合は操作全体を取り消します。'}</p>{#if error}<p class="error-box" role="alert">{error}</p>{/if}<div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button disabled={busy} onclick={() => act(async () => { await api(`/import?replace=${replace}`, 'POST', upload?.[0]); close(); await changed(); notify('Import が完了しました'); })}>Import</Button></div></Dialog>
{:else if modal}
  <Dialog title={modal === 'key' ? 'API キーを作成' : modal === 'hook' ? 'Webhook を追加' : modal === 'edit-user' ? 'ユーザーを変更' : 'ユーザーを追加'} description={modal === 'edit-user' ? target?.label : undefined} {close}>
    <form class="form-stack" onsubmit={create}>
      {#if modal === 'key' || modal === 'hook'}<label>名前<input bind:value={name} required /></label>{/if}
      {#if modal === 'hook'}<label>送信先 URL<input type="url" bind:value={url} required /></label><label>コレクション<select bind:value={collection}><option value="">すべてのコレクション</option>{#each collections as c (c.slug)}<option value={c.slug}>{c.name}</option>{/each}</select></label>{/if}
      {#if modal === 'user'}<label>メールアドレス<input type="email" bind:value={email} required /></label>{/if}
      {#if modal === 'user' || modal === 'edit-user'}<label>{modal === 'user' ? 'パスワード' : '新しいパスワード（変更時のみ）'}<input type="password" bind:value={password} minlength="12" required={modal === 'user'} autocomplete="new-password" /></label>{/if}
      {#if modal !== 'hook'}<label>ロール<select bind:value={role}><option value="viewer">閲覧者</option>{#if user.role !== 'viewer'}<option value="editor">編集者</option>{/if}{#if modal !== 'key'}<option value="admin">管理者</option>{/if}</select></label>{/if}
      {#if error}<p class="error-box" role="alert">{error}</p>{/if}
      <div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button type="submit" disabled={busy}>保存</Button></div>
    </form>
  </Dialog>
{/if}
