<script lang="ts">
  import { version } from '../../../package.json';
  import { onMount } from 'svelte';
  import { Activity, ArrowDownUp, ArrowRight, Boxes, ChevronRight, CircleHelp, Command, Database, LayoutDashboard, Layers3, LogOut, Menu, Plus, Search, Settings as SettingsIcon, Table2, X } from '$lib/icons';
  import { api, ApiError, display, errorMessage, formatDate, type Collection, type HubEvent, type Page, type QueryResult, type SavedQuery, type User } from '$lib/api';
  import { nameSchema, slugSchema } from '$lib/validation';
  import { colorModeKey, readColorMode, type ColorMode } from '$lib/theme';
  import SortableList from '$lib/components/SortableList.svelte';
  import Auth from '$lib/components/Auth.svelte';
  import Button from '$lib/components/ui/button/button.svelte';
  import CollectionEditor from '$lib/components/CollectionEditor.svelte';
  import CollectionPanel from '$lib/components/CollectionPanel.svelte';
  import Dashboard from '$lib/components/Dashboard.svelte';
  import Dialog from '$lib/components/Dialog.svelte';
  import Queries from '$lib/components/Queries.svelte';
  import Settings from '$lib/components/Settings.svelte';
  import Templates from '$lib/components/Templates.svelte';
  import '../app.css';

  const nav = [
    { id: 'overview', name: '概要', icon: LayoutDashboard },
    { id: 'collections', name: 'コレクション', icon: Database },
    { id: 'dashboards', name: 'ダッシュボード', icon: Boxes },
    { id: 'queries', name: '保存済みクエリ', icon: ArrowDownUp },
    { id: 'templates', name: 'テンプレート', icon: Layers3 },
  ];
  let user = $state<User>();
  let configured = $state(false);
  let ready = $state(false);
  let failure = $state('');
  let collections = $state<Collection[]>([]);
  let pages = $state<Page[]>([]);
  let queries = $state<SavedQuery[]>([]);
  let event = $state<HubEvent>();
  let connected = $state(false);
  let route = $state('overview');
  let menu = $state(false);
  let colorMode = $state<ColorMode>('system');
  let systemTheme: MediaQueryList;
  let modal = $state('');
  let toast = $state('');
  let toastTimer: ReturnType<typeof setTimeout>;
  let pageName = $state('');
  let pageSlug = $state('');
  let pageDescription = $state('');
  let formError = $state('');
  let saving = $state(false);
  let searchText = $state('');
  let search = $state<QueryResult>();
  let searching = $state(false);
  let submittedSearch = $state('');
  let searchRequest = 0;
  const [section, slug, recordID] = $derived(route.split('/'));
  const currentCollection = $derived(collections.find((c) => c.slug === slug));
  const currentPage = $derived(pages.find((p) => p.slug === slug));
  const edit = $derived(user?.role === 'editor' || user?.role === 'admin');
  const recordCount = $derived(collections.reduce((total, item) => total + item.count, 0));

  function updateRoute() { route = window.location.hash.slice(1) || 'overview'; menu = false; }
  function navigate(to: string) { window.location.hash = to; menu = false; }
  function applyTheme() {
    const dark = colorMode === 'dark' || (colorMode === 'system' && systemTheme.matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#101e19' : '#142b27');
  }
  function changeColorMode(mode: ColorMode) {
    colorMode = mode;
    try { localStorage.setItem(colorModeKey, mode); } catch {}
    applyTheme();
  }
  function syncColorMode(event?: StorageEvent) {
    if (event && event.key !== null && event.key !== colorModeKey) return;
    colorMode = readColorMode();
    applyTheme();
  }
  async function init() {
    failure = ''; ready = false;
    try {
      configured = (await api<{ configured: boolean }>('/setup')).configured;
      if (configured) {
        try { await enter(await api<User>('/me')); }
        catch (e) { if (!(e instanceof ApiError && e.status === 401)) throw e; }
      }
    } catch (e) { failure = errorMessage(e); } finally { ready = true; }
  }
  async function refresh() {
    const [c, p, q] = await Promise.all([api<Collection[]>('/collections'), api<Page[]>('/pages'), api<SavedQuery[]>('/queries')]);
    collections = c; pages = p; queries = q;
  }
  async function enter(value: User) {
    configured = true; user = value;
    try { await refresh(); } catch (e) { failure = errorMessage(e); }
  }
  async function logout() {
    try { await api('/logout', 'POST'); user = undefined; collections = []; pages = []; queries = []; navigate('overview'); }
    catch (e) { notify(errorMessage(e)); }
  }
  function notify(message: string) { toast = message; clearTimeout(toastTimer); toastTimer = setTimeout(() => toast = '', 4500); }
  function openSearch() { modal = 'search'; formError = ''; }
  function keydown(e: KeyboardEvent) {
    if (user && (e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); openSearch(); }
  }
  onMount(() => {
    systemTheme = window.matchMedia('(prefers-color-scheme: dark)');
    syncColorMode();
    systemTheme.addEventListener('change', applyTheme);
    window.addEventListener('storage', syncColorMode);
    updateRoute(); void init();
    window.addEventListener('hashchange', updateRoute);
    window.addEventListener('keydown', keydown);
    return () => {
      systemTheme.removeEventListener('change', applyTheme);
      window.removeEventListener('storage', syncColorMode);
      window.removeEventListener('hashchange', updateRoute);
      window.removeEventListener('keydown', keydown);
      clearTimeout(toastTimer);
    };
  });
  $effect(() => {
    if (!user) return;
    const stream = new EventSource('/api/v1/events');
    let timer: ReturnType<typeof setTimeout>;
    stream.onopen = () => connected = true;
    stream.onerror = () => connected = false;
    stream.addEventListener('change', (message) => {
      event = JSON.parse(message.data) as HubEvent;
      clearTimeout(timer); timer = setTimeout(() => refresh().catch((e) => failure = errorMessage(e)), 200);
    });
    return () => { clearTimeout(timer); stream.close(); connected = false; };
  });
  function createPage() { pageName = ''; pageSlug = ''; pageDescription = ''; formError = ''; modal = 'page'; }
  async function savePage(e: SubmitEvent) {
    e.preventDefault(); saving = true; formError = '';
    try {
      const slug = slugSchema.parse(pageSlug.trim()); const name = nameSchema.parse(pageName);
      if (pages.some((p) => p.slug === slug)) throw new Error('この識別子はすでに使用されています。');
      await api(`/pages/${slug}`, 'PUT', { slug, name, description: pageDescription, widgets: [] });
      await refresh(); modal = ''; navigate(`dashboards/${slug}`); notify('ダッシュボードを作成しました');
    } catch (e) { formError = errorMessage(e); } finally { saving = false; }
  }
  async function runSearch(e?: SubmitEvent, offset = 0) {
    e?.preventDefault();
    const text = e ? searchText.trim() : submittedSearch;
    if (!text) { search = undefined; return; }
    const ticket = ++searchRequest; searching = true; formError = '';
    try {
      const result = await api<QueryResult>(`/search?${new URLSearchParams({ q: text, limit: '30', offset: String(offset) })}`);
      if (ticket === searchRequest) { search = result; submittedSearch = text; searchOffset = offset; }
    } catch (e) { if (ticket === searchRequest) formError = errorMessage(e); }
    finally { if (ticket === searchRequest) searching = false; }
  }
  let searchOffset = $state(0);
</script>

{#if !ready}
  <main class="startup"><span class="brand-icon"><Layers3 size={23} /></span><span>読み込み中…</span></main>
{:else if !user && failure}
  <main class="startup"><span class="brand-icon"><Layers3 size={23} /></span><h1>Information Hub に接続できません</h1><p>{failure}</p><Button onclick={init}>再試行</Button></main>
{:else if !user}
  <Auth setup={!configured} {enter} />
{:else}
  <div class="app-shell">
    {#if menu}<button class="mobile-scrim" aria-label="メニューを閉じる" onclick={() => menu = false}></button>{/if}
    <aside class:menu class="sidebar">
      <a href="#overview" class="brand"><span class="brand-icon"><Layers3 size={21} /></span><span class="brand-name">Information Hub</span><small class="brand-version">v{version}</small></a>
      <div class="workspace-tag"><span class="workspace-symbol"><Boxes size={16} /></span><div><strong>ワークスペース</strong><small>セルフホスト</small></div></div>
      <nav class="main-nav" aria-label="メインメニュー">
        {#each nav as item (item.id)}{@const Icon = item.icon}
          <a href={`#${item.id}`} class:active={section === item.id} aria-current={section === item.id ? 'page' : undefined}><Icon size={18} /><span>{item.name}</span>{#if section === item.id}<ChevronRight size={14} class="nav-chevron" />{/if}</a>
        {/each}
        {#if pages.length}<div class="nav-group">ページ</div>{#each pages as page (page.slug)}<a href={`#dashboards/${page.slug}`} class="sub-nav" class:active={section === 'dashboards' && currentPage?.slug === page.slug}><span class="nav-dot"></span><span>{page.name}</span></a>{/each}{/if}
      </nav>
      <div class="sidebar-bottom"><a class:active={section === 'settings'} href="#settings"><SettingsIcon size={18} /><span>設定</span></a>
        <div class="profile"><span class="avatar">{user.email.slice(0, 2).toUpperCase()}</span><div><strong title={user.email}>{user.email}</strong><small>{user.role === 'admin' ? '管理者' : user.role === 'editor' ? '編集者' : '閲覧者'}</small></div><button class="sidebar-exit" aria-label="ログアウト" title="ログアウト" onclick={logout}><LogOut size={17} /></button></div>
      </div>
    </aside>

    <div class="app-body">
      <header class="topbar">
        <div class="topbar-left"><Button variant="ghost" size="icon" class="mobile-toggle" aria-label="メニューを開く" onclick={() => menu = !menu}><Menu size={21} /></Button><span class="workspace-label">ワークスペース</span><ChevronRight size={14} /><strong>{nav.find((item) => item.id === section)?.name ?? '設定'}</strong></div>
        <div class="topbar-actions"><button class="top-search" onclick={openSearch}><Search size={17} /><span>横断検索</span><kbd><Command size={12} /> K</kbd></button><a class="help-link" href="/api/v1/openapi.yaml" title="OpenAPI" aria-label="OpenAPI" target="_blank" rel="noreferrer"><CircleHelp size={20} /></a></div>
      </header>

      <main class="main-content" id="main-content">
        {#if failure}<p class="error-box" role="alert">{failure} <button class="text-button" onclick={async () => { try { await refresh(); failure = ''; } catch (e) { failure = errorMessage(e); } }}>再試行</button></p>{/if}
        {#if section === 'overview'}
          <div class="page-heading overview-heading"><div><p class="breadcrumb">ワークスペース</p><h1>概要</h1><p>コレクションとダッシュボードの状況が確認できます。</p></div>{#if edit}<Button onclick={() => modal = 'collection'}><Plus size={17} />コレクションを作成</Button>{/if}</div>
          <div class="metrics-grid">
            <a href="#collections" class="panel metric-card"><div class="metric-top"><span class="feature-icon"><Database size={20} /></span><ArrowRight size={17} /></div><strong>{collections.length.toLocaleString('ja-JP')}</strong><span>コレクション</span></a>
            <button class="panel metric-card" onclick={openSearch}><div class="metric-top"><span class="feature-icon blue"><Table2 size={20} /></span><ArrowRight size={17} /></div><strong>{recordCount.toLocaleString('ja-JP')}</strong><span>総レコード数</span></button>
            <a href="#dashboards" class="panel metric-card"><div class="metric-top"><span class="feature-icon violet"><LayoutDashboard size={20} /></span><ArrowRight size={17} /></div><strong>{pages.length.toLocaleString('ja-JP')}</strong><span>ダッシュボード</span></a>
          </div>
          <div class="overview-grid">
            <section class="panel"><div class="panel-header"><div><h2>コレクション</h2><p>ワークスペースのデータソース</p></div><a class="button button-outline button-sm" href="#collections">すべて表示 <ArrowRight size={14} /></a></div>
              {#if collections.length}{#each collections.slice(0, 5) as item (item.slug)}{@render collectionRow(item)}{/each}
              {:else}<div class="empty-state overview-empty"><span class="empty-icon"><Database size={25} /></span><h3>コレクションがありません</h3><p>管理するデータの項目を定義して、<br />レコードの登録を始めましょう。</p>{#if edit}<Button variant="outline" onclick={() => modal = 'collection'}><Plus size={16} />コレクションを作成</Button>{/if}</div>{/if}
            </section>
            <section class="panel quick-panel"><div class="panel-header"><div><h2>クイックアクセス</h2><p>設定やテンプレートに移動</p></div></div>
              <a class="quick-row" href="#templates"><span class="icon-tile"><Layers3 size={18} /></span><span><strong>テンプレート</strong><small>用途に合った構成を導入</small></span><ChevronRight size={16} /></a>
              <a class="quick-row" href="#dashboards"><span class="icon-tile blue"><LayoutDashboard size={18} /></span><span><strong>ダッシュボード</strong><small>データをウィジェットで表示</small></span><ChevronRight size={16} /></a>
              <a class="quick-row" href="#settings"><span class="icon-tile violet"><SettingsIcon size={18} /></span><span><strong>設定</strong><small>API キーと外部連携</small></span><ChevronRight size={16} /></a>
            </section>
          </div>
          <div class="overview-footer"><Activity size={16} /><span class="status-dot" class:online={connected}></span>{connected ? 'リアルタイム更新に接続済み' : 'イベント接続を待機中'}</div>
        {:else if section === 'collections' && currentCollection}
          {#key currentCollection.slug}<CollectionPanel {collections} collection={currentCollection} {edit} {event} {recordID} changed={refresh} {notify} />{/key}
        {:else if section === 'collections'}
          <div class="page-heading"><div><p class="breadcrumb">データ管理</p><h1>コレクション</h1><p>スキーマを定義してレコードを管理します。</p></div>{#if edit}<Button onclick={() => modal = 'collection'}><Plus size={17} />コレクションを作成</Button>{/if}</div>
          <section class="panel"><div class="panel-header"><div><h2>コレクション一覧 <span class="count-badge">{collections.length}</span></h2></div></div>
            {#if collections.length}<SortableList items={collections} kind="collections" {edit} changed={refresh} {notify}>{#snippet children(item)}{@render collectionRow(item)}{/snippet}</SortableList>{:else}<div class="empty-state"><span class="feature-icon"><Database size={24} /></span><h2>コレクションがありません</h2>{#if edit}<Button variant="outline" onclick={() => modal = 'collection'}><Plus size={16} />コレクションを作成</Button>{/if}</div>{/if}
          </section>
        {:else if section === 'dashboards' && currentPage}
          {#key currentPage.slug}<Dashboard {pages} page={currentPage} {collections} {queries} {event} {edit} changed={refresh} {notify} />{/key}
        {:else if section === 'dashboards'}
          <div class="page-heading"><div><p class="breadcrumb">可視化</p><h1>ダッシュボード</h1><p>テーブル、グラフ、地図などを組み合わせてページを作成できます。</p></div>{#if edit}<Button onclick={createPage}><Plus size={17} />ダッシュボードを作成</Button>{/if}</div>
          {#if pages.length}<div class="template-grid"><SortableList items={pages} kind="pages" {edit} changed={refresh} {notify}>{#snippet children(page)}<a class="panel template-card" href={`#dashboards/${page.slug}`}><span class="feature-icon"><LayoutDashboard size={22} /></span><h2>{page.name}</h2><p>{page.description || `${page.widgets.length} 件のウィジェット`}</p><span class="card-link">ダッシュボードを開く <ArrowRight size={15} /></span></a>{/snippet}</SortableList></div>
          {:else}<div class="panel empty-state"><span class="feature-icon"><LayoutDashboard size={24} /></span><h2>ダッシュボードがありません</h2>{#if edit}<Button variant="outline" onclick={createPage}><Plus size={16} />ダッシュボードを作成</Button>{/if}</div>{/if}
        {:else if section === 'queries'}<Queries {queries} {collections} {edit} changed={refresh} {notify} />
        {:else if section === 'templates'}<Templates {collections} {pages} {queries} {edit} admin={user.role === 'admin'} changed={refresh} {navigate} {notify} />
        {:else if section === 'settings'}<Settings {user} {collections} changed={refresh} {notify} {colorMode} {changeColorMode} />
        {:else}<section class="panel empty-state"><h1>ページが見つかりません</h1><a class="button button-outline" href="#overview">概要へ戻る</a></section>{/if}
      </main>
    </div>
  </div>
{/if}

{#snippet collectionRow(item: Collection)}
  <a class="list-row collection-row" href={`#collections/${item.slug}`}><span class="icon-tile"><Database size={18} /></span><span class="row-main"><strong>{item.name}</strong><small>{item.description || item.slug}</small></span><span class="count-badge">{item.count.toLocaleString('ja-JP')} 件</span><ChevronRight size={16} /></a>
{/snippet}

{#if modal === 'collection'}<CollectionEditor close={() => modal = ''} saved={async (value) => { await refresh(); navigate(`collections/${value.slug}`); notify('コレクションを作成しました'); }} />
{:else if modal === 'page'}<Dialog title="ダッシュボードを作成" close={() => modal = ''}>
  <form class="form-stack" onsubmit={savePage}><label>名前<input bind:value={pageName} placeholder="例：アクティビティ" required /></label><label>識別子<input bind:value={pageSlug} placeholder="activity" required /></label><label>説明<input bind:value={pageDescription} /></label>
    {#if formError}<p class="error-box" role="alert">{formError}</p>{/if}<div class="dialog-actions"><Button variant="outline" onclick={() => modal = ''}>キャンセル</Button><Button type="submit" disabled={saving}>作成</Button></div>
  </form></Dialog>
{:else if modal === 'search'}<Dialog title="横断検索" description="すべてのコレクションからレコードを検索します。" close={() => modal = ''} wide>
  <form class="search-form global-search" onsubmit={runSearch}><label class="search-field"><Search size={18} /><input type="search" aria-label="検索語" placeholder="レコード名や値で検索" bind:value={searchText} required /></label><Button type="submit" disabled={searching}>検索</Button></form>
  {#if formError}<p class="error-box" role="alert">{formError}</p>{/if}
  {#if search}<div class="search-summary">「{submittedSearch}」 · {search.total} 件</div>
    {#each search.records as item (`${item.collection}/${item.id}`)}<a class="search-result" href={`#collections/${item.collection}/${item.id}`} onclick={() => modal = ''}><span class="icon-tile"><Table2 size={17} /></span><span class="row-main"><strong>{display(item.data.title ?? item.data.name ?? item.data.subject ?? item.id)}</strong><small>{collections.find((c) => c.slug === item.collection)?.name ?? item.collection} · {formatDate(item.updatedAt)}</small></span><ChevronRight size={16} /></a>{:else}<div class="table-empty">検索条件に一致するレコードがありません</div>{/each}
    {#if search.total > 30}<div class="dialog-actions"><Button variant="outline" disabled={searchOffset === 0 || searching} onclick={() => runSearch(undefined, searchOffset - 30)}>前へ</Button><Button variant="outline" disabled={searchOffset + 30 >= search.total || searching} onclick={() => runSearch(undefined, searchOffset + 30)}>次へ</Button></div>{/if}
  {/if}
</Dialog>{/if}
{#if toast}<div class="toast" role="status"><span class="status-dot online"></span>{toast}<Button variant="ghost" size="icon" aria-label="通知を閉じる" onclick={() => toast = ''}><X size={16} /></Button></div>{/if}
