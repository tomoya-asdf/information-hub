<script lang="ts">
  import { BarChart3, LayoutDashboard, Pencil, Plus, Save, Trash2 } from '$lib/icons';
  import { api, errorMessage, parseObject, pretty, type Collection, type HubEvent, type Notify, type Page, type SavedQuery, type Widget } from '$lib/api';
  import BoardGrid from './widgets/BoardGrid.svelte';
  import Button from './ui/button/button.svelte';
  import Dialog from './Dialog.svelte';

  let { page, collections, queries, event, edit, changed, notify }: {
    page: Page; collections: Collection[]; queries: SavedQuery[]; event?: HubEvent; edit: boolean; changed: () => Promise<void>; notify: Notify;
  } = $props();
  const widgetTypes: [Widget['type'], string][] = [['form','入力フォーム'],['combo','コンボボックス'],['list','リストボックス'],['date','日付選択'],['counter','カウンター'],['activity','活動カレンダー'],['table','テーブル'],['chart','グラフ'],['map','地図'],['timeline','タイムライン'],['stat','統計'],['markdown','Markdown']];
  let draft = $state<Widget[]>([]);
  let name = $state('');
  let description = $state('');
  let editing = $state(false);
  let version = $state(0);
  let grid = $state.raw<BoardGrid>();
  let busy = $state(false);
  let error = $state('');
  let modal = $state('');
  const direct = (type: Widget['type']) => ['form', 'counter', 'activity'].includes(type);
  let form = $state<Widget>();
  let options = $state('');
  let localError = $state('');
  let filterWidget = $state('');
  let filterField = $state('');
  const selector = (type: Widget['type']) => ['combo', 'list', 'date'].includes(type);
  const standalone = (type: Widget['type']) => type === 'markdown' || type === 'date';
  let inlineQuery = $state('');
  const widgets = $derived(editing ? draft : page.widgets);
  const controls = $derived(widgets.filter(w => selector(w.type) && w.id !== form?.id));

  function start() { draft = structuredClone($state.snapshot(page.widgets)); name = page.name; description = page.description ?? ''; editing = true; version++; }
  function stop() { editing = false; error = ''; version++; }
  function configure(id?: string) {
    const snapshot = grid?.snapshot() ?? draft;
    const current = snapshot.find((w) => w.id === id);
    const identifier = crypto.getRandomValues(new Uint32Array(1))[0].toString(16);
    form = current ? { ...current } : { id: `widget-${identifier}`, type: 'table', title: 'テーブル', x: 0, y: Math.max(0, ...snapshot.map((w) => w.y + w.h)), w: 6, h: 4 };
    const { filterWidget: source, filterField: field, ...rest } = form.options ?? {};
    filterWidget = String(source ?? ''); filterField = String(field ?? '');
    options = pretty(rest); inlineQuery = form.query ? pretty(form.query) : ''; localError = ''; modal = 'widget';
  }
  function deleteWidget(id: string) { draft = (grid?.snapshot() ?? draft).filter((widget) => widget.id !== id).map(widget => {
    if (widget.options?.filterWidget !== id) return widget;
    const { filterWidget, filterField, ...options } = widget.options;
    return { ...widget, options };
  }); version++; }
  function saveWidget(e: SubmitEvent) {
    e.preventDefault(); if (!form) return;
    try {
      const snapshot = grid?.snapshot() ?? draft;
      const geometry = snapshot.find((w) => w.id === form?.id);
      const w = { ...form, ...(geometry ? { x: geometry.x, y: geometry.y, w: geometry.w, h: geometry.h } : {}), options: parseObject(options) };
      if (direct(w.type)) delete w.savedQuery;
      if (!direct(w.type) && !standalone(w.type) && inlineQuery.trim()) w.query = parseObject(inlineQuery) as Widget['query']; else delete w.query;
      if (filterWidget && !selector(w.type) && !direct(w.type) && !standalone(w.type)) {
        w.options.filterWidget = filterWidget;
        w.options.filterField = filterField.trim();
        if (!w.options.filterField) throw new Error('絞り込む項目を指定してください。');
      }
      if (standalone(w.type)) { delete w.collection; delete w.savedQuery; }
      if (!standalone(w.type) && !w.savedQuery && !w.query && !w.collection) throw new Error('データソースを選択してください。');
      draft = geometry ? snapshot.map((item) => item.id === w.id ? w : item) : [...snapshot, w];
      version++; modal = '';
    } catch (e) { localError = errorMessage(e); }
  }
  async function save() {
    busy = true; error = '';
    try { await api(`/pages/${page.slug}`, 'PUT', { slug: page.slug, name, description, widgets: grid?.snapshot() ?? draft }); await changed(); stop(); notify('ダッシュボードを保存しました'); }
    catch (e) { error = errorMessage(e); } finally { busy = false; }
  }
  async function remove() {
    busy = true;
    try { await api(`/pages/${page.slug}`, 'DELETE'); window.location.hash = 'dashboards'; await changed(); notify('ダッシュボードを削除しました'); }
    catch (e) { error = errorMessage(e); modal = ''; } finally { busy = false; }
  }
</script>

<div class="page-heading"><div><p class="breadcrumb"><a href="#dashboards">ダッシュボード</a><span>/</span>{page.name}</p><h1>{page.name}</h1>{#if page.description}<p>{page.description}</p>{/if}</div>
  <div class="heading-actions">
    {#if editing}<Button variant="outline" onclick={stop}>キャンセル</Button><Button variant="outline" onclick={() => configure()}><Plus size={16} />ウィジェットを追加</Button><Button onclick={save} disabled={busy || !name.trim()}><Save size={16} />配置を保存</Button>
    {:else if edit}<Button variant="outline" onclick={start}><Pencil size={16} />編集</Button>{/if}
  </div>
</div>
{#if error}<p class="error-box" role="alert">{error}</p>{/if}
{#if editing}<div class="panel board-meta"><div class="form-grid"><label>ページ名<input bind:value={name} required /></label><label>説明<input bind:value={description} /></label></div><p>ウィジェットの見出しをドラッグして移動し、右下のハンドルでサイズを変更できます。</p></div>{/if}
{#if widgets.length}
  {#key version}<BoardGrid {collections} {edit} {notify} {widgets} {editing} {event} {queries} {configure} remove={deleteWidget} bind:this={grid} />{/key}
{:else}
  <div class="panel empty-state"><span class="feature-icon"><LayoutDashboard size={24} /></span><h2>ウィジェットがありません</h2><p>テーブル、グラフ、統計などを追加してデータを表示できます。</p>{#if edit}<Button onclick={() => { if (!editing) start(); configure(); }}><Plus size={16} />ウィジェットを追加</Button>{/if}</div>
{/if}
{#if editing}<div class="collection-delete"><Button variant="ghost" onclick={() => modal = 'delete'}><Trash2 size={15} />ダッシュボードを削除</Button></div>{/if}

{#if modal === 'widget' && form}
  <Dialog title="ウィジェットの設定" close={() => modal = ''} wide>
    <form class="form-stack" onsubmit={saveWidget}>
      <div class="form-grid"><label>タイトル<input bind:value={form.title} required /></label><label>表示形式<select bind:value={form.type} onchange={() => { if (form) { form.title = widgetTypes.find(([type]) => type === form?.type)?.[1] ?? form.title; options = form.type === 'markdown' ? pretty({ markdown: '## メモ\n' }) : form.type === 'combo' || form.type === 'list' ? pretty({ value: 'name', label: 'name' }) : pretty({}); } }}>
        {#each widgetTypes as [value, label]}<option value={value}>{label}</option>{/each}
      </select></label></div>
      {#if !standalone(form.type)}<div class="form-grid"><label>コレクション<select value={form.collection ?? ''} onchange={(e) => { if (form) { form.collection = e.currentTarget.value || undefined; if (form.collection) form.savedQuery = undefined; } }}><option value="">選択</option>{#each collections as c (c.slug)}<option value={c.slug}>{c.name}</option>{/each}</select></label>
        {#if !direct(form.type)}<label>保存済みクエリ<select value={form.savedQuery ?? ''} onchange={(e) => { if (form) { form.savedQuery = e.currentTarget.value || undefined; if (form.savedQuery) { form.collection = undefined; inlineQuery = ''; } } }}><option value="">選択</option>{#each queries as q (q.slug)}<option value={q.slug}>{q.name}</option>{/each}</select></label>{/if}</div>
        {#if !direct(form.type)}<details><summary>インラインクエリを設定</summary><label>クエリ JSON<textarea class="code-input" rows="4" bind:value={inlineQuery} disabled={!!form.savedQuery}></textarea></label></details>{/if}
      {/if}
      {#if !direct(form.type) && !standalone(form.type) && !selector(form.type) && controls.length}
        <div class="form-grid">
          <label>絞り込みに使うウィジェット<select bind:value={filterWidget}><option value="">なし</option>
            {#each controls as control}<option value={control.id}>{control.title}</option>{/each}
          </select></label>
          {#if filterWidget}<label>絞り込む項目の識別子<input required bind:value={filterField} placeholder="例：day" /></label>{/if}
        </div>
      {/if}
      <label>表示オプション JSON <textarea class="code-input" rows="5" bind:value={options} spellcheck="false" required></textarea><small>
        {#if form.type === 'form'}登録先のスキーマから入力欄を生成します。設定例は docs/forms.md を参照してください。
        {:else if form.type === 'counter' || form.type === 'activity'}日付・回数の項目名を dayField、countField で指定します（既定は day、times）。
        {:else if form.type === 'chart'}label（横軸）、value（値）、kind（bar または line）
        {:else if form.type === 'map'}latitude、longitude、label
        {:else if form.type === 'timeline'}date、label
        {:else if form.type === 'stat'}value、unit。value を省略するとレコード数を表示します。体重（kg）には bmiCollection と heightField（身長 cm）で BMI を併記できます。
        {:else if form.type === 'date'}初期値は今日です。連動する統計やテーブルの設定で、このウィジェットと日付項目を選択してください。
        {:else if form.type === 'combo' || form.type === 'list'}value（値）と label（表示名）に項目の識別子を指定します。連動する統計やテーブルの設定で、このウィジェットを選択してください。
        {:else if form.type === 'markdown'}markdown に表示する本文を指定します。
        {:else}columns に表示するフィールド識別子の配列を指定できます。{/if}
      </small></label>
      {#if localError}<p role="alert" class="error-box">{localError}</p>{/if}
      <div class="dialog-actions"><Button variant="outline" onclick={() => modal = ''}>キャンセル</Button><Button type="submit"><BarChart3 size={16} />適用</Button></div>
    </form>
  </Dialog>
{:else if modal === 'delete'}<Dialog title="ダッシュボードを削除" close={() => modal = ''}><p>「{page.name}」を削除します。</p><div class="dialog-actions"><Button variant="outline" onclick={() => modal = ''}>キャンセル</Button><Button variant="danger" onclick={remove} disabled={busy}>削除</Button></div></Dialog>{/if}
