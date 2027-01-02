<script lang="ts">
  import { BarChart3, LayoutDashboard, Pencil, Plus, Save, Trash2 } from '$lib/icons';
  import { api, errorMessage, parseObject, pretty, type Collection, type HubEvent, type Notify, type Page, type SavedQuery, type Widget } from '$lib/api';
  import { type Designer, type Action } from '$lib/designer.svelte';
  import {onMount} from 'svelte';
  import {isLayout,layouts,visualizations,childIDs,viewFields,type Rule} from '$lib/widgets';
  import BoardGrid from './widgets/BoardGrid.svelte';
  import Button from './ui/button/button.svelte';
  import Dialog from './Dialog.svelte';

  let { pages, page, collections, queries, event, edit, changed, notify }: {
    pages: Page[]; page: Page; collections: Collection[]; queries: SavedQuery[]; event?: HubEvent; edit: boolean; changed: () => Promise<void>; notify: Notify;
  } = $props();
  const widgetTypes: [Widget['type'], string][] = [['form','入力フォーム'],['text','テキスト入力'],['number','数値入力'],['checkbox','チェックボックス'],['button','ボタン'],['formula','計算結果'],['subform','サブフォーム'],['combo','コンボボックス'],['list','リストボックス'],['date','日付選択'],['activity','活動カレンダー'],['table','テーブル'],['chart','グラフ'],['map','地図'],['timeline','タイムライン'],['stat','統計'],['markdown','Markdown'],...Object.entries({...layouts,...visualizations}) as [Widget['type'],string][]];
  let config = $state<Designer>({});
  let actionName = $state('');
  let action = $state<Action>({});
  let steps = $state('[]');
  let vars = $state('{}');
  const builtins = ['save','cancel','new','view','edit','refresh'];
  const actionNames = $derived([...builtins,...Object.keys(config.actions ?? {}),...pages.filter(p=>p.slug!==page.slug).flatMap(p=>Object.keys((p.designer as Designer)?.actions ?? {}).map(key=>p.slug+':'+key))]);
  const target = $derived(collections.find(c=>c.slug===config.collection));
  let draft = $state<Widget[]>([]);
  let name = $state('');
  let description = $state('');
  let editing = $state(false);
  let version = $state(0);
  let grid = $state.raw<BoardGrid>();
  let busy = $state(false);
  let error = $state('');
  let modal = $state('');
  const direct = (type: Widget['type']) => ['form', 'activity'].includes(type);
  let form = $state<Widget>();
  let options = $state('');
  let localError = $state('');
  let filterWidget = $state('');
  let filterField = $state('');
  const selector = (type: Widget['type']) => ['combo','list','date','text','number','checkbox','formula'].includes(type);
  const standalone = (type: Widget['type']) => Object.hasOwn(layouts,type) || ['markdown','date','text','number','checkbox','formula','button','subform'].includes(type);
  let inlineQuery = $state('');
  const widgets = $derived(editing ? draft : page.widgets);
  let external=$state<{slug:string;format:string}[]>([]);
  onMount(()=>{api<typeof external>('/sources').then(list=>external=list??[]).catch(()=>external=[])});
  function arrayOption<T>(key:string):T[]{
    try {const value=parseObject(options)[key];return Array.isArray(value)?value:[]}
    catch{return []}
  }
  const children=$derived(arrayOption<string>('children'));
  const rules=$derived(arrayOption<Rule>('conditions'));
  function rule(i:number,changes:Partial<Rule>){
    setOption('conditions',rules.map((r,index)=>i===index?{...r,...changes}:r));
  }
  function shiftChild(i:number){
    const next=[...children];
    [next[i-1],next[i]]=[next[i],next[i-1]];
    setOption('children',next);
  }
  const controls = $derived(widgets.filter(w => selector(w.type) && w.id !== form?.id));

  function start() {
    if (grid?.pending() && !confirm('未保存の入力を破棄して配置を編集しますか？')) return;
    config = structuredClone($state.snapshot(page.designer ?? {})); vars = pretty(config.variables ?? {}); draft = structuredClone($state.snapshot(page.widgets)); name = page.name; description = page.description ?? ''; editing = true; version++; }
  function stop() { editing = false; error = ''; version++; }
  function editAction(key = '') {
    actionName=key;
    action=structuredClone($state.snapshot(config.actions?.[key] ?? {script:'hub.message("完了しました");'}));
    steps=pretty(action.steps ?? []);localError='';modal='action';
  }
  function saveAction() {
    try {
      if(!/^[a-z0-9][a-z0-9_-]{0,63}$/.test(actionName) || builtins.includes(actionName)) throw Error('予約語以外の識別子を指定してください');
      const parsed=JSON.parse(steps); if (!Array.isArray(parsed)) throw Error('操作は配列で指定します');
      config.actions={...config.actions,[actionName]:{...action,steps:parsed}};modal='';
    } catch(e){localError=errorMessage(e)}
  }
  function option(key:string) {
    try {return String(parseObject(options)[key] ?? '')}catch{return ''}
  }
  function setOption(key:string,value:unknown){
    try {const o=parseObject(options); if(value===''||value===false) delete o[key];else o[key]=value; options=pretty(o); localError='';}catch(e){localError=errorMessage(e)}
  }
  function configure(id?: string) {
    const snapshot = grid?.snapshot() ?? draft;
    const current = snapshot.find((w) => w.id === id);
    const identifier = crypto.getRandomValues(new Uint32Array(1))[0].toString(16);
    form = current ? { ...current } : { id: `widget-${identifier}`, type: 'table', title: 'テーブル', x: 0, y: Math.max(0, ...snapshot.map((w) => w.y + w.h)), w: 6, h: 4 };
    const { filterWidget: source, filterField: field, ...rest } = form.options ?? {};
    filterWidget = String(source ?? ''); filterField = String(field ?? ''); if (!filterWidget && field) rest.filterField=field;
    options = pretty(rest); inlineQuery = form.query ? pretty(form.query) : ''; localError = ''; modal = 'widget';
  }
  function deleteWidget(id: string) { draft = (grid?.snapshot() ?? draft).filter((widget) => widget.id !== id).map(widget => {
    if(widget.options){
      const next={...widget.options};
      if(Array.isArray(next.children))next.children=next.children.filter(k=>k!==id);
      if(Array.isArray(next.conditions))next.conditions=next.conditions.filter(r=>r.widget!==id && r.endWidget!==id);
      widget={...widget,options:next};
    }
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
      if(w.collection?.startsWith('@')){
        inlineQuery=pretty({...inlineQuery.trim()?parseObject(inlineQuery):{},collection:w.collection});
        delete w.collection;
      }
      if (direct(w.type)) delete w.savedQuery;
      if (!direct(w.type) && !standalone(w.type) && inlineQuery.trim()) w.query = parseObject(inlineQuery) as Widget['query']; else delete w.query;
      if (filterWidget.trim() && !selector(w.type) && !direct(w.type) && !standalone(w.type)) {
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
    try { config.variables=parseObject(vars); await api(`/pages/${page.slug}`, 'PUT', { slug: page.slug, name, description, designer:config, widgets: grid?.snapshot() ?? draft }); await changed(); stop(); notify('ダッシュボードを保存しました'); }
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
{#if editing}<div class="panel board-meta"><div class="form-grid"><label>ページ名<input bind:value={name} required /></label><label>説明<input bind:value={description} /></label></div><p>ウィジェットの見出しをドラッグして移動し、右下のハンドルでサイズを変更できます。</p>
  <details><summary>フォームとイベント</summary>
    <div class="form-grid">
      <label>フォームの保存先<select bind:value={config.collection}><option value="">非連結</option>{#each collections as item}<option value={item.slug}>{item.name}</option>{/each}</select></label>
      <label>初期モード<select bind:value={config.mode}><option value="new">新規・テーブル選択で編集</option><option value="view">閲覧</option></select></label>
      {#each [['onLoad','表示時'],['beforeSave','保存前'],['afterSave','保存後']] as [key,label]}
        <label>{label}<select value={String(config[key] ?? '')} onchange={e=>config[key]=e.currentTarget.value}><option value="">なし</option>{#each actionNames as a}<option value={a}>{a}</option>{/each}</select></label>
      {/each}
      <label>ページ変数 JSON<textarea class="code-input" bind:value={vars}></textarea></label>
    </div>
    <div class="inline"><Button size="sm" onclick={()=>editAction()}>アクションを追加</Button>
      {#each Object.keys(config.actions ?? {}) as key}<Button size="sm" variant="outline" onclick={()=>editAction(key)}>{key}</Button>{/each}
    </div>
  </details>
</div>{/if}
{#if widgets.length}
  {#key version}<BoardGrid {pages} ancestors={[page.slug]} config={editing ? config : (page.designer ?? {})} {collections} {edit} {notify} {widgets} {editing} {event} {queries} {configure} remove={deleteWidget} bind:this={grid} />{/key}
{:else}
  <div class="panel empty-state"><span class="feature-icon"><LayoutDashboard size={24} /></span><h2>ウィジェットがありません</h2><p>テーブル、グラフ、統計などを追加してデータを表示できます。</p>{#if edit}<Button onclick={() => { if (!editing) start(); configure(); }}><Plus size={16} />ウィジェットを追加</Button>{/if}</div>
{/if}
{#if editing}<div class="collection-delete"><Button variant="ghost" onclick={() => modal = 'delete'}><Trash2 size={15} />ダッシュボードを削除</Button></div>{/if}

{#if modal === 'action'}
 <Dialog title="共通アクション" wide close={()=>modal=''}>
  <div class="form-stack">
   <label>識別子<input bind:value={actionName} placeholder="check-price" /></label>
   <label>JavaScript<textarea class="code-input" rows="7" bind:value={action.script}></textarea><small>例　if (form.price &gt; 0) hub.message("確認済み");</small></label>
   <details><summary>連続操作とエラー処理</summary>
    <label>スクリプトの前に実行する操作 JSON<textarea class="code-input" rows="5" bind:value={steps}></textarea></label>
    <label>エラー時のアクション<select bind:value={action.onError}><option value="">エラーを表示</option>{#each actionNames.filter(a=>a!==actionName) as name}<option>{name}</option>{/each}</select></label>
   </details>
   {#if localError}<p role="alert" class="error-box">{localError}</p>{/if}
   <div class="dialog-actions">{#if config.actions?.[actionName]}<Button variant="danger" onclick={()=>{if(config.actions && confirm('削除しますか？')){delete config.actions[actionName];modal=''}}}>削除</Button>{/if}<Button onclick={saveAction}>適用</Button></div>
  </div>
 </Dialog>
{:else if modal === 'widget' && form}
  <Dialog title="ウィジェットの設定" close={() => modal = ''} wide>
    <form class="form-stack" onsubmit={saveWidget}>
      <div class="form-grid"><label>タイトル<input bind:value={form.title} required /></label><label>表示形式<select bind:value={form.type} onchange={() => { if (form) { form.title = widgetTypes.find(([type]) => type === form?.type)?.[1] ?? form.title; options = form.type === 'markdown' ? pretty({ markdown: '## メモ\n' }) : form.type === 'combo' || form.type === 'list' ? pretty({ value: 'name', label: 'name' }) : pretty({}); } }}>
        {#each widgetTypes as [value, label]}<option value={value}>{label}</option>{/each}
      </select></label></div>
      {#if !standalone(form.type)}<div class="form-grid"><label>コレクション<select value={form.collection ?? (form.query?.collection?.startsWith('@')?form.query.collection:'')} onchange={(e) => { if (form) { form.collection = e.currentTarget.value || undefined; if (form.collection) {form.savedQuery = undefined; inlineQuery=''; delete form.query;} } }}><option value="">選択</option>{#each collections as c (c.slug)}<option value={c.slug}>{c.name}</option>{/each}{#if !direct(form.type)}{#each external as item}<option value={'@'+item.slug}>外部 · {item.slug}（{item.format}）</option>{/each}{/if}</select></label>
        {#if !direct(form.type)}<label>クエリ<select value={form.savedQuery ?? ''} onchange={(e) => { if (form) { form.savedQuery = e.currentTarget.value || undefined; if (form.savedQuery) { form.collection = undefined; inlineQuery = ''; } } }}><option value="">選択</option>{#each queries as q (q.slug)}<option value={q.slug}>{q.name}</option>{/each}</select></label>{/if}</div>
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
      {#if isLayout(form)}
        <fieldset class="form-stack"><legend>中に配置するウィジェット</legend>
          {#each children as id,i}
            <div class="inline"><strong>{widgets.find(w=>w.id===id)?.title??id}</strong>
              <Button size="sm" variant="outline" disabled={!i} onclick={()=>shiftChild(i)}>上へ</Button>
              <Button size="sm" variant="ghost" onclick={()=>setOption('children',children.filter(k=>k!==id))}>外す</Button>
            </div>
          {/each}
          <label>追加する項目<select onchange={e=>{if(e.currentTarget.value)setOption('children',[...children,e.currentTarget.value]);e.currentTarget.value=''}}>
            <option value="">選択してください</option>
            {#each widgets.filter(w=>w.id!==form?.id&&!children.includes(w.id)&&!widgets.some(p=>p.id!==form?.id&&childIDs(p).includes(w.id))) as w}
              <option value={w.id}>{w.title}</option>
            {/each}
          </select></label>
          {#if form.type==='split'}<label class="check-label"><input type="checkbox" checked={option('vertical')==='true'} onchange={e=>setOption('vertical',e.currentTarget.checked)}/>上下に分割</label>{/if}
          {#if form.type==='responsive'}<label>各項目の最小幅（px）<input type="number" min="110" value={option('minWidth')} onchange={e=>setOption('minWidth',e.currentTarget.value)}/></label>{/if}
          <small>配置の編集中は項目ごとに設定できます。保存するとこの枠内にまとまります。</small>
        </fieldset>
      {/if}
      {#if viewFields[form.type]}
        <datalist id="view-fields">{#each Object.keys(collections.find(c=>c.slug===(form?.collection||form?.query?.collection))?.schema.properties??{}) as k}<option value={k}></option>{/each}</datalist>
        <div class="form-grid">
          {#each Object.entries(viewFields[form.type]) as [k,caption]}
            <label>{caption}<input list="view-fields" value={option(k)} onchange={e=>setOption(k,e.currentTarget.value)}/></label>
          {/each}
          {#if form.type==='kanban'}
            <label>列の順序（カンマ区切り）<input value={arrayOption<string>('lanes').join(',')} onchange={e=>setOption('lanes',e.currentTarget.value.split(',').map(s=>s.trim()).filter(Boolean))}/></label>
          {/if}
        </div>
      {/if}
      {#if !direct(form.type)&&!standalone(form.type)&&controls.length}
        <details open={rules.length>0}><summary>複数条件・期間で絞り込む</summary>
          {#each rules as r,i}
            <div class="form-grid">
              <label>入力元<select required value={r.widget} onchange={e=>rule(i,{widget:e.currentTarget.value})}>
                {#each controls as control}<option value={control.id}>{control.title}</option>{/each}
              </select></label>
              <label>対象列<input required value={r.field} onchange={e=>rule(i,{field:e.currentTarget.value})}/></label>
              <label>条件<select value={r.op} onchange={e=>rule(i,{op:e.currentTarget.value})}>
                {#each [['eq','一致'],['ne','不一致'],['contains','含む'],['gte','以上'],['lte','以下'],['dateRange','期間内（日時）']] as [k,v]}<option value={k}>{v}</option>{/each}
              </select></label>
              {#if r.op==='dateRange'}
                <label>終了日<select required value={r.endWidget??''} onchange={e=>rule(i,{endWidget:e.currentTarget.value})}><option value="">選択</option>
                  {#each controls.filter(w=>w.type==='date') as control}<option value={control.id}>{control.title}</option>{/each}
                </select></label>
                <label>タイムゾーン<input value={r.timezone??'Asia/Tokyo'} onchange={e=>rule(i,{timezone:e.currentTarget.value})}/></label>
              {/if}
              <Button variant="ghost" onclick={()=>setOption('conditions',rules.filter((_,index)=>index!==i))}>条件を削除</Button>
            </div>
          {/each}
          <Button variant="outline" onclick={()=>setOption('conditions',[...rules,{widget:controls[0].id,field:'',op:'eq'}])}>条件を追加</Button>
        </details>
      {/if}
      <small>ウィジェット ID　{form.id}</small>
      <div class="form-grid">
        {#if selector(form.type) && form.type!=='formula'}
          <label>入力先<select value={option('field')} onchange={e=>setOption('field',e.currentTarget.value)}><option value="">非連結</option>{#each Object.keys(target?.schema.properties ?? {}) as key}<option>{key}</option>{/each}</select></label>
          <label class="check-label"><input type="checkbox" checked={option('required')==='true'} onchange={e=>setOption('required',e.currentTarget.checked)} />必須入力</label>
        {/if}
        {#if form.type==='subform'}
          <label>埋め込むページ<select required value={option('page')} onchange={e=>setOption('page',e.currentTarget.value)}><option value="">選択</option>{#each pages.filter(p=>p.slug!==page.slug) as p}<option value={p.slug}>{p.name}</option>{/each}</select></label>
        {/if}
        {#each (form.type==='form' ? [['onChange','入力変更時'],['beforeSave','保存前'],['afterSave','保存後']] : form.type==='button' ? [['onClick','クリック時']] : form.type==='table' ? [['onSelect','行の選択時']] : selector(form.type) ? [['onChange','入力変更時']] : []) as [key,title]}
          <label>{title}<select value={option(key)} onchange={e=>setOption(key,e.currentTarget.value)}><option value="">なし</option>{#each actionNames as a}<option value={a}>{a}</option>{/each}</select></label>
        {/each}
        {#if form.type==='formula'||form.type==='stat'}
          <label>参照先（最終更新レコード）<select value={option('lookup')} onchange={e=>setOption('lookup',e.currentTarget.value)}><option value="">なし</option>{#each collections as item}<option value={item.slug}>{item.name}</option>{/each}</select></label>
          <label>{form.type==='stat'?'併記する値':'計算式'}（JavaScript）<input value={option('expression')} onchange={e=>setOption('expression',e.currentTarget.value)} placeholder="form.price * form.qty" /></label>
        {/if}
        {#if filterWidget}<label>日時項目のタイムゾーン<input value={option('timezone')} onchange={e=>setOption('timezone',e.currentTarget.value)} placeholder="Asia/Tokyo（日付のみなら空欄）" /></label>{/if}
      </div>
      <details><summary>条件とデータ連携（JavaScript）</summary>
        <div class="form-grid">{#each [['visibleIf','表示条件'],['readOnlyIf','読み取り専用条件'],['highlightIf','強調条件'],['validate','入力条件'],['filterExpression','絞り込み値'],['filterField','対象項目'],['paramsExpression','クエリ引数']] as [key,label]}
          {#if key!=='filterField'||!filterWidget}<label>{label}<input value={option(key)} onchange={e=>setOption(key,e.currentTarget.value)} /></label>{/if}
        {/each}</div>
      </details>
      <label>表示オプション JSON <textarea class="code-input" rows="5" bind:value={options} spellcheck="false" required></textarea><small>
        {#if form.type === 'form'}登録先のスキーマから入力欄を生成します。設定例は docs/forms.md を参照してください。
        {:else if form.type === 'activity'}日付・回数の項目名を dayField、countField で指定します（既定は day、times）。
        {:else if form.type === 'chart'}label（横軸）、value（値）、kind（bar または line）
        {:else if form.type === 'map'}latitude、longitude、label
        {:else if form.type === 'timeline'}date、label
        {:else if form.type === 'stat'}value、unit。value を省略するとレコード数を表示します。併記する値には row と lookup を参照できます。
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
