<script lang="ts">
  import { Activity, ArrowDownToLine, ArrowRight, Boxes, CreditCard, GitBranch, Layers3, Mail, MapPin, Plus, Rss, Smartphone, Workflow } from '$lib/icons';
  import { api, errorMessage, parseObject, type Collection, type Notify, type Page, type SavedQuery, type Template } from '$lib/api';
  import { slugSchema } from '$lib/validation';
  import Dialog from './Dialog.svelte';
  import JsonDialog from './JsonDialog.svelte';
  import Button from './ui/button/button.svelte';

  let { collections, pages, queries, edit, admin, changed, navigate, notify }: {
    collections: Collection[]; pages: Page[]; queries: SavedQuery[]; edit: boolean; admin: boolean;
    changed: () => Promise<void>; navigate: (route: string) => void; notify: Notify;
  } = $props();
  const icons = { 'iphone-events': Smartphone, owntracks: MapPin, 'mail-events': Mail, payments: CreditCard, 'http-monitor': Activity, 'rss-items': Rss, 'github-events': GitBranch };
  let templates = $state<Template[]>([]);
  let template = $state<Template>();
  let mode = $state('');
  let source = $state('');
  let key = $state('');
  let hubUrl = $state('');
  let sourceUrl = $state('');
  let intervalMinutes = $state<number | undefined>(30);
  let mailSource = $state('gmail');
  let ownTracksWebhook = $state('');
  let result = $state('');
  let error = $state('');
  let busy = $state(false);
  const scheduled = $derived(template?.workflow === 'http-monitor' || template?.workflow === 'rss-items');
  const ownTracksLink = $derived(ownTracksConfigLink(ownTracksWebhook));

  async function load() { templates = await api<Template[]>('/templates'); }
  $effect(() => { load().catch((e) => error = errorMessage(e)); });
  function choose(t: Template) {
    if (!hubUrl) hubUrl = window.location.origin;
    sourceUrl = ''; intervalMinutes = 30; mailSource = 'gmail'; ownTracksWebhook = '';
    template = t; result = ''; key = ''; error = ''; mode = 'details';
  }
  function close() { key = ''; mode = ''; error = ''; }
  function ownTracksConfigLink(raw: string) {
    try {
      const url = new URL(raw);
      if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash) return '';
      const config = { _type: 'configuration', mode: 3, url: url.href, auth: true };
      return `owntracks:///config?inline=${encodeURIComponent(btoa(JSON.stringify(config)))}`;
    } catch {
      return '';
    }
  }
  function requiresInstall(t: Template) {
    return t.bundle.collections?.some((entry) => !collections.some((item) => item.slug === entry.slug))
      || t.bundle.pages?.some((entry) => !pages.some((item) => item.slug === entry.slug))
      || t.bundle.queries?.some((entry) => !queries.some((item) => item.slug === entry.slug));
  }
  function installedDestination(t: Template) {
    const page = t.bundle.pages?.[0];
    if (page) return { route: `dashboards/${page.slug}`, label: 'ダッシュボードを開く' };
    const collection = t.bundle.collections?.[0];
    if (collection) return { route: `collections/${collection.slug}`, label: 'コレクションを開く' };
    if (t.bundle.queries?.length) return { route: 'queries', label: '保存済みクエリを開く' };
  }
  async function installBundle(t: Template) {
    await api(`/templates/${t.slug}/install`, 'POST');
    await changed();
    notify('テンプレートを導入しました');
  }
  async function install() {
    if (!template) return;
    const selected = template;
    busy = true; error = '';
    try {
      await installBundle(selected);
      if (mode !== 'details' || template?.slug !== selected.slug) return;
      close();
      const destination = installedDestination(selected);
      if (destination) navigate(destination.route);
    }
    catch (e) { error = errorMessage(e); } finally { busy = false; }
  }
  function submitWorkflow(event: SubmitEvent) {
    event.preventDefault();
    if (!template) return;
    if (event.submitter?.getAttribute('value') === 'create') {
      void deploy();
      return;
    }
    const params = new URLSearchParams({ hubUrl });
    if (scheduled) {
      params.set('sourceUrl', sourceUrl);
      params.set('intervalMinutes', String(intervalMinutes));
    }
    if (template.workflow === 'mail-events') params.set('mailSource', mailSource);
    const link = document.createElement('a');
    link.href = `/api/v1/templates/${template.slug}/workflow?${params}`;
    link.download = `${template.slug}-n8n.json`;
    link.click();
  }
  async function deploy() {
    if (!template) return;
    if (!key) { error = 'n8n API キーを入力してください'; return; }
    const selected = template;
    const options = scheduled ? { sourceUrl, intervalMinutes } : {};
    const input = { apiKey: key, hubUrl, ...options, ...(selected.workflow === 'mail-events' ? { mailSource } : {}) };
    busy = true; error = '';
    try {
      if (requiresInstall(selected)) await installBundle(selected);
      const response = await api<{ url: string }>(`/integrations/n8n/workflows/${selected.slug}`, 'POST', input);
      result = response.url;
      notify('n8n にワークフローを作成しました');
    }
    catch (e) { error = errorMessage(e); } finally { key = ''; busy = false; }
  }
  function fromPage() {
    const page = pages.find((p) => p.slug === source);
    const queryNames = new Set(page?.widgets.map((w) => w.savedQuery).filter(Boolean));
    const saved = queries.filter((q) => queryNames.has(q.slug));
    const names = new Set<string>();
    function add(slug?: string) {
      if (!slug || names.has(slug)) return;
      names.add(slug);
      const dependency = collections.find(c => c.slug === slug);
      for (const rel of dependency?.relations ?? []) add(rel.collection);
      for (const field of Object.values(dependency?.schema.properties ?? {})) {
        const sources = (field as { 'x-sources'?: unknown })?.['x-sources'];
        if (Array.isArray(sources)) for (const item of sources) {
          if (typeof item?.collection === 'string') add(item.collection);
        }
      }
    }
    for (const w of page?.widgets ?? []) { add(w.collection); add(w.query?.collection); }
    for (const q of saved) add(q.query.collection);
    return { slug: page ? `${page.slug.slice(0, 55)}-template` : '', name: page?.name ?? '', description: page?.description ?? '', bundle: {
      format: 1, pages: page ? [page] : [], queries: saved, collections: collections.filter((c) => names.has(c.slug)).map(({ version, count, createdAt, ...value }) => value),
    } };
  }
  async function save(raw: string) {
    const object = parseObject(raw);
    const slug = slugSchema.parse(object.slug);
    if (template && mode === 'edit' && template.slug !== slug) throw new Error('識別子が異なります。');
    await api(`/templates/${slug}`, 'PUT', object); await load(); notify('テンプレートを保存しました');
  }
  async function remove() {
    if (!template) return;
    busy = true;
    try { await api(`/templates/${template.slug}`, 'DELETE'); await load(); close(); notify('テンプレートを削除しました'); }
    catch (e) { error = errorMessage(e); } finally { busy = false; }
  }
</script>

<div class="page-heading"><div><p class="breadcrumb">ワークスペース</p><h1>テンプレート</h1><p>スキーマ、クエリ、ダッシュボードをまとめて導入します。</p></div>{#if edit}<Button onclick={() => { source = ''; template = undefined; mode = 'source'; }}><Plus size={16} />テンプレートを作成</Button>{/if}</div>
{#if error && !mode}<p role="alert" class="error-box">{error}</p>{/if}
<div class="template-grid">
  {#each templates as t (t.slug)}
    {@const Icon = icons[t.slug as keyof typeof icons] ?? Layers3}
    <button class="panel template-card" onclick={() => choose(t)}><span class="feature-icon"><Icon size={22} /></span><h2>{t.name}</h2><p>{t.description || 'ワークスペースのテンプレート'}</p><span class="card-link">詳細を見る <ArrowRight size={15} /></span></button>
  {/each}
</div>

{#if mode === 'details' && template}
  {@const destination = installedDestination(template)}
  <Dialog title={template.name} description={template.description} {close} wide>
    <div class="form-stack">
      <div class="dependency-strip"><Boxes size={18} /><span>{template.bundle.collections?.length ?? 0} コレクション · {template.bundle.queries?.length ?? 0} クエリ · {template.bundle.pages?.length ?? 0} ダッシュボード</span></div>
      {#if template.instructions}<p>{template.instructions}</p>{/if}
      {#if destination && !requiresInstall(template)}
        <div class="heading-actions">
          <strong class="count-badge">導入済み</strong>
          <a class="card-link" href={`#${destination.route}`} onclick={close}>{destination.label} <ArrowRight size={15} /></a>
        </div>
      {:else if edit}
        <Button onclick={install} disabled={busy}><Plus size={16} />{busy ? '導入中…' : 'テンプレートを導入'}</Button>
      {/if}
      {#if template.setupSteps?.length}
        <section class="form-stack">
          <h3>設定手順</h3>
          <ol class="setup-steps">
            {#each template.setupSteps as step}
              <li>{step}</li>
            {/each}
          </ol>
        </section>
      {/if}
      {#if template.workflow === 'iphone-events'}
        <section class="integration-box form-stack">
          <h3><Smartphone size={18} />iPhone ショートカット</h3>
          {#if template.shortcutLinks?.direct}
            <a class="button button-outline" href={template.shortcutLinks.direct} rel="noreferrer">n8n なしで追加</a>
          {/if}
          {#if template.shortcutLinks?.n8n}
            <a class="button button-outline" href={template.shortcutLinks.n8n} rel="noreferrer">n8n 用を追加</a>
          {/if}
          {#if template.shortcutLinks}
            <p>iPhone で追加し、送信先と認証情報を入力します。</p>
          {:else}
            <p>追加ボタンを表示するには、管理者が iPhone で作成したショートカットの iCloud 共有リンクをサーバーに設定します。</p>
          {/if}
          <p>メールやメッセージの受信時に実行するには、iPhone のショートカットアプリでオートメーションを設定します。</p>
        </section>
      {/if}
      {#if template.workflow === 'owntracks'}
        <section class="integration-box form-stack">
          <h3><MapPin size={18} />OwnTracks に設定を取り込む</h3>
          <label>Webhook の HTTPS 本番 URL<input type="url" bind:value={ownTracksWebhook} placeholder="https://n8n.example.com/webhook/information-hub-owntracks" /></label>
          <p>端末で外部設定の取り込みを許可すると、接続先と HTTP モードをまとめて設定できます。認証情報は OwnTracks で入力します。</p>
          {#if ownTracksLink}
            <a class="button button-outline" href={ownTracksLink}>OwnTracks で設定を開く</a>
          {/if}
        </section>
      {/if}
      {#if template.workflow}
        <section class="integration-box form-stack">
          <h3><Workflow size={18} />n8n ワークフロー</h3>
          <form class="form-stack" onsubmit={submitWorkflow}>
            <label>n8n から見える Information Hub の URL<input type="url" bind:value={hubUrl} placeholder="https://hub.example.com" required /></label>
            {#if scheduled}
              <label>{template.workflow === 'rss-items' ? 'フィード URL' : '監視対象 URL'}<input type="url" bind:value={sourceUrl} required /></label>
              <label>実行間隔（分）<input type="number" min="1" max="59" step="1" bind:value={intervalMinutes} required /></label>
            {/if}
            {#if template.workflow === 'mail-events'}
              <label>メールの取り込み元<select bind:value={mailSource}>
                <option value="gmail">Gmail</option>
                <option value="imap">iCloud メール（IMAP）</option>
                <option value="webhook">既存フローからの Webhook</option>
              </select></label>
            {/if}
            <p>Save to information-hub には、編集者 API キーを設定した Header Auth 資格情報を割り当てます。</p>
            <div class="heading-actions"><Button type="submit" value="download" variant="outline" disabled={busy}><ArrowDownToLine size={16} />ワークフロー JSON</Button></div>
            {#if admin}
              <label>n8n API キー<input type="password" bind:value={key} autocomplete="off" /></label>
              <div><Button variant="outline" type="submit" value="create" disabled={busy}>{requiresInstall(template) ? '導入して n8n に作成' : '接続先 n8n に作成'}</Button></div>
            {/if}
          </form>
          {#if result}<a class="card-link" href={result} target="_blank" rel="noreferrer">n8n でワークフローを開く <ArrowRight size={15} /></a>{/if}
        </section>
      {/if}

      {#if edit && !(template.slug in icons)}<div class="inline"><Button variant="outline" onclick={() => mode = 'edit'}>編集</Button><Button variant="danger" onclick={() => mode = 'delete'}>削除</Button></div>{/if}
      {#if error}<p role="alert" class="error-box">{error}</p>{/if}
    </div>
  </Dialog>
{:else if mode === 'source'}
  <Dialog title="テンプレートを作成" {close}><form class="form-stack" onsubmit={(e) => { e.preventDefault(); mode = 'new'; }}>
    <label>依存関係を取得するダッシュボード<select bind:value={source}><option value="">選択せずに JSON を入力</option>{#each pages as p (p.slug)}<option value={p.slug}>{p.name}</option>{/each}</select></label>
    <div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button type="submit">次へ</Button></div>
  </form></Dialog>
{:else if mode === 'new' || mode === 'edit'}<JsonDialog title="テンプレートを保存" initial={mode === 'edit' ? template : fromPage()} {close} submit={save} />
{:else if mode === 'delete'}<Dialog title="テンプレートを削除" {close}><p>「{template?.name}」を削除します。</p>{#if error}<p role="alert" class="error-box">{error}</p>{/if}<div class="dialog-actions"><Button variant="outline" onclick={close}>キャンセル</Button><Button variant="danger" onclick={remove} disabled={busy}>削除</Button></div></Dialog>{/if}

<style>
  .setup-steps { margin: 0; padding-inline-start: 1.5rem; list-style: decimal; }
  .setup-steps li { padding-inline-start: .25rem; }
  .setup-steps li + li { margin-top: .45rem; }
</style>
