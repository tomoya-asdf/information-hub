import { SvelteMap } from 'svelte/reactivity';
import { api, errorMessage, type Page, type Widget, type Collection, type RecordItem, type QueryResult, type Notify } from './api';
import { initial, type Fields, type Values } from './forms';
import { localDay } from './activity';
import { validateData } from './validation';

export type Step = { type: string; name?: string; value?: unknown; expression?: string; when?: string; collection?: string; id?: string; data?: Values; revision?: number; changes?: unknown[]; params?: Values; action?: string; url?: string; };
export type Action = { script?: string; steps?: Step[]; onError?: string };
export type Designer = Values & { collection?: string; variables?: Values; actions?: Record<string, Action>; onLoad?: string; beforeSave?: string; afterSave?: string; mode?: string };
export type Context = Values & { row?: Values };
export const literal = (value: unknown) => typeof value === 'string' ? value : '';
export function dayFor(w: Widget) {
  const zone = literal(w.options?.dayTimezone);
  if (!zone) return localDay();
  try { return new Intl.DateTimeFormat('sv-SE', { timeZone: zone }).format(new Date()); }
  catch { return localDay(); }
}
export async function evaluate(context: Context, expressions: Record<string,string>, script?: string) {
  const src = [script, ...Object.values(expressions)].join(' ');
  context = Object.fromEntries(Object.entries(context).filter(([key])=>new RegExp('\\b'+key+'\\b').test(src)));
  return api<{ values: Values; commands?: Step[] }>('/evaluate','POST',{context,expressions,script});
}
// Adapter for bundles created before generic statistic annotations.
export function widgetOptions(w: Widget): Values {
  const o=w.options ?? {};
  if (!o.bmiCollection || o.expression) return o;
  const height='lookup['+JSON.stringify(o.heightField ?? 'height')+']';
  const kg='row['+JSON.stringify(o.value ?? 'kg')+']';
  return {...o,lookup:o.bmiCollection,expression:height+' > 0 && '+kg+' > 0 ? "BMI " + ('+kg+' / ('+height+' / 100) ** 2).toFixed(1) : "BMI —"'};
}
const safe = (key: string) => key && !['__proto__','constructor','prototype'].includes(key);
export class Workspace {
  values = new SvelteMap<string, unknown>();
  results = new SvelteMap<string, Values[]>();
  variables = $state<Values>({});
  form = $state<Values>({});
  record = $state<RecordItem>();
  dirty = $state(false);
  busy = $state(false);
  viewing = $state(false);
  revision = $state(0);
  url = $state<Values>({});
  edit = $state(false);
  constructor(public config: Designer, public widgets: Widget[], public collections: Collection[], public pages: Page[],
    edit: boolean, public notify: Notify, public parent?: Workspace) {
    this.edit = edit;
    this.variables = { ...config.variables };
    this.url = Object.fromEntries(new URLSearchParams(location.search));
    for (const w of widgets) {
      if (w.type === 'date') this.values.set(w.id, dayFor(w));
      else if (w.options?.default !== undefined) this.values.set(w.id, w.options.default);
    }
    this.reset();
  }
  get target() { return this.collections.find(c => c.slug === this.config.collection); }
  get readonly() { return !this.edit || this.viewing; }
  value(w: Widget) {
    const key = literal(w.options?.field);
    return key ? this.form[key] : this.values.get(w.id);
  }
  put(w: Widget, value: unknown) {
    const key = literal(w.options?.field);
    if (safe(key)) {
      if (this.readonly) return;
      if (value === undefined) delete this.form[key]; else this.form[key] = value;
      this.dirty = true;
    } else if (JSON.stringify(this.values.get(w.id)) !== JSON.stringify(value)) this.values.set(w.id,value);
  }
  reset(record?: RecordItem, view = this.config.mode === 'view') {
    this.record = record;
    this.form = record ? { ...record.data } : initial((this.target?.schema.properties ?? {}) as Fields);
    this.dirty = false; this.viewing = view;
  }
  context(extra: Context = {}) {
    return {
      widgets: Object.fromEntries(this.widgets.map(w => [w.id,this.value(w)])),
      results: Object.fromEntries(this.results), form:this.form, record:this.record ?? null, vars:this.variables,
      url:this.url, dirty:this.dirty, parent:this.parent?.form, parentRecord:this.parent?.record ?? null, ...extra,
    };
  }
  async change(w: Widget, value: unknown) {
    this.put(w,value);
    await this.trigger(w.options?.onChange,{value});
  }
  async select(w: Widget, item: RecordItem) {
    if (this.target?.slug === item.collection) {
      if (this.dirty && !confirm('未保存の入力を破棄して選択しますか？')) return;
      this.reset(item);
    }
    this.values.set(w.id,item.id);
    await this.trigger(w.options?.onSelect,{row:item.data,selected:item});
  }
  async trigger(name: unknown, extra: Context = {}) {
    if (!name) return;
    try { await this.run(String(name), extra); } catch (err) { this.notify(errorMessage(err)); }
  }
  async save(depth: number) {
    if (!this.target || this.readonly || this.busy) throw Error('入力先と編集権限を確認してください');
    this.busy = true;
    try {
      if (this.config.beforeSave) await this.run(this.config.beforeSave,{},depth+1);
      for (const w of this.widgets) {
        const value = this.value(w);
        if (w.options?.required && (value == null || value === '')) throw Error(w.title + ' を入力してください');
        if (w.options?.validate && !(await evaluate(this.context({value}),{ok:String(w.options.validate)})).values.ok) throw Error(w.title + ' の入力条件を確認してください');
      }
      const path = '/collections/' + this.target.slug;
      const data = await api<Values>(path + '/calculate','POST',{data:this.form});
      await validateData(this.target.schema,data);
      const r = this.record;
      const saved = await api<RecordItem>(path + '/records' + (r ? '/' + r.id : ''),r ? 'PUT':'POST',{data,revision:r?.revision});
      this.reset(saved,false); this.revision++; this.notify('保存しました');
      if (this.config.afterSave) await this.run(this.config.afterSave,{row:saved.data},depth+1);
    } finally { this.busy=false; }
  }
  async run(name: string, extra: Context = {}, depth=0, budget={steps:64}): Promise<void> {
    if (depth>8 || --budget.steps<0) throw Error('アクションが循環しているか上限を超えています');
    const [source, key] = name.includes(':') ? name.split(':') : ['',name];
    const config = source ? this.pages.find(p=>p.slug===source)?.designer as Designer : this.config;
    const action = config?.actions?.[key];
    const steps = [...(action?.steps ?? (action ? [] : [{ type:name }]))] as Step[];
    if (action?.script) steps.push({ type:'script', value:action.script });
    try {
      for (const step of steps) {
        if (--budget.steps<0) throw Error('操作数が上限を超えています');
        const ctx=this.context(extra);
        if (step.when && !(await evaluate(ctx,{ok:step.when})).values.ok) continue;
        const value = step.expression ? (await evaluate(ctx,{value:step.expression})).values.value : step.value;
        const dest=step.name ?? '';
        const set=(v:unknown)=>{ if (safe(dest)) this.variables[dest]=v; };
        switch (step.type) {
          case 'script': {
            const {commands}=await evaluate(ctx,{},String(value));
            if (commands) steps.push(...commands);
            break;
          }
          case 'call': await this.run(dest,extra,depth+1,budget);break;
          case 'set': set(value);break;
          case 'setWidget': {
            const w=this.widgets.find(w=>w.id===dest);
            if (!w) throw Error('対象のウィジェットがありません');
            this.put(w,value); break;
          }
          case 'message':this.notify(String(value ?? ''));break;
          case 'error':throw Error(String(value));
          case 'refresh':this.revision++;break;
          case 'navigate': {
            const route=String(value);
            if (!/^(dashboards|queries|collections|overview)(\/[a-z0-9_-]+){0,2}$/.test(route)) throw Error('遷移先が無効です');
            location.hash=route;break;
          }
          case 'new':if (!this.dirty || confirm('入力を破棄して新規作成しますか？')) this.reset(undefined,false);break;
          case 'cancel':this.reset(this.record);break;
          case 'view':this.viewing=true;break;
          case 'edit':if(this.edit)this.viewing=false;break;
          case 'save':
            if (!confirm('フォームの内容を「' + (this.target?.name ?? '') + '」に保存しますか？')) throw Error('操作を中止しました');
            await this.save(depth); break;
          case 'query': {
            if (!/^[a-z0-9_-]+$/.test(step.id ?? '')) throw Error('クエリ識別子が無効です');
            const result=await api<QueryResult>('/queries/'+step.id+'/run','POST',{params:step.params ?? value});
            set(result.groups.length ? result.groups : result.records.map(r=>({...r.data,$id:r.id,$revision:r.revision})));break;
          }
          case 'apply':
            if(!this.edit || !/^[a-z0-9_-]+$/.test(step.id ?? '') || !confirm('操作クエリ '+step.id+'（'+step.action+'）を実行しますか？')) throw Error('操作を中止しました');
            set(await api('/queries/'+step.id+'/apply','POST',{params:step.params ?? value,action:step.action}));this.revision++;break;
          case 'transaction': case 'create': case 'update': case 'delete': {
            const changes=step.type==='transaction'?step.changes ?? value:[{collection:step.collection,action:step.type,id:step.id,revision:step.revision,data:step.data ?? value}];
            if (!this.edit || !confirm('変更を実行しますか？\n'+JSON.stringify(changes).slice(0,700))) throw Error('操作を中止しました');
            set(await api('/transaction','POST',{changes}));this.revision++;break;
          }
          case 'request': {
            const data=step.data ?? value;
            if (!this.edit || !confirm('次の宛先にデータを送信しますか？\n'+step.url+'\n'+JSON.stringify(data ?? {}).slice(0,700))) throw Error('送信を中止しました');
            set(await api('/actions/request','POST',{url:step.url,data}));break;
          }
          default:throw Error('不明なアクション '+step.type);
        }
      }
    } catch(err) {
      if(!action?.onError) throw err;
      await this.run(action.onError,{...extra,error:errorMessage(err)},depth+1,budget);
    }
  }
}
