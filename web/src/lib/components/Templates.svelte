<script lang="ts">
  import { Activity, ArrowDownToLine, ArrowRight, Boxes, CreditCard, GitBranch, Layers3, Mail, MapPin, Plus, Rss, Smartphone, Workflow } from '$lib/icons';
  import { api, errorMessage, parseObject, type Collection, type Notify, type Page, type SavedQuery, type Template } from '$lib/api';
  import { slugSchema } from '$lib/validation';
  import Dialog from './Dialog.svelte';
  import JsonDialog from './JsonDialog.svelte';
  import Button from './ui/button/button.svelte';

  let { collections, pages, queries, edit, admin, changed, notify }: {
    collections: Collection[]; pages: Page[]; queries: SavedQuery[]; edit: boolean; admin: boolean; changed: () => Promise<void>; notify: Notify;
  } = $props();
  const icons = { 'iphone-events': Smartphone, owntracks: MapPin, 'mail-events': Mail, payments: CreditCard, 'http-monitor': Activity, 'rss-items': Rss, 'github-events': GitBranch };
  let templates = $state<Template[]>([]);
  let template = $state<Template>();
  let mode = $state('');
  let source = $state('');
  let key = $state('');
  let hubUrl = $state('');
  let result = $state('');
  let error = $state('');
  let busy = $state(false);

  async function load() { templates = await api<Template[]>('/templates'); }
  $effect(() => { load().catch((e) => error = errorMessage(e)); });
  function choose(t: Template) {
    if (!hubUrl) hubUrl = window.location.origin;
    template = t; result = ''; key = ''; error = ''; mode = 'details';
  }
  function close() { key = ''; mode = ''; error = ''; }
  async function install() {
    if (!template) return;
    busy = true; error = '';
    try { await api(`/templates/${template.slug}/install`, 'POST'); await changed(); notify('テンプレートを導入しました'); }
    catch (e) { error = errorMessage(e); } finally { busy = false; }
  }
  async function deploy() {
    if (!template) return;
    busy = true; error = '';
    try { const response = await api<{ url: string }>(`/integrations/n8n/workflows/${template.slug}`, 'POST', { apiKey: key, hubUrl }); result = response.url; notify('n8n にワークフローを作成しました'); }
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
      for (const rel of collections.find((c) => c.slug === slug)?.relations ?? []) add(rel.collection);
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
  <Dialog title={template.name} description={template.description} {close} wide>
    <div class="form-stack">
      <div class="dependency-strip"><Boxes size={18} /><span>{template.bundle.collections?.length ?? 0} コレクション · {template.bundle.queries?.length ?? 0} クエリ · {template.bundle.pages?.length ?? 0} ダッシュボード</span></div>
      {#if template.instructions}<p>{template.instructions}</p>{/if}
      {#if edit}<Button onclick={install} disabled={busy}><Plus size={16} />テンプレートを導入</Button>{/if}
      {#if template.workflow}
        <section class="integration-box form-stack"><h3><Workflow size={18} />n8n ワークフロー</h3><label>n8n から見える information-hub URL<input type="url" bind:value={hubUrl} placeholder="https://hub.example.com" /></label>
          <p>n8n で HTTP Header Auth 資格情報を割り当て、保存用ノードに information-hub の Bearer API キーを設定します。Webhook 受信用の資格情報は別に作成してください。</p>
          <a class="button button-outline" href={`/api/v1/templates/${template.slug}/workflow?${new URLSearchParams({ hubUrl })}`} download><ArrowDownToLine size={16} />ワークフロー JSON</a>
          {#if admin}<form class="form-stack" onsubmit={(e) => { e.preventDefault(); void deploy(); }}><label>n8n API キー<input type="password" bind:value={key} autocomplete="off" required /></label><Button variant="outline" type="submit" disabled={busy}>接続先 n8n に作成</Button></form>{/if}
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
