<script lang="ts">
  import RecordEditor from '../RecordEditor.svelte';
  import {api, type Collection, display, errorMessage, type Notify, type Widget, type RecordItem} from '$lib/api';
  import type {Values} from '$lib/forms';
  import {attachment,imageFile,urlFor} from '$lib/attachments';
  import Dialog from '../Dialog.svelte';
  let {collections,rows,options,lookup,widget,records,editable,notify,changed}:{
    collections:Collection[];rows:Values[]; options:Values; lookup:Values;widget:Widget;records:RecordItem[];
    editable:boolean;notify:Notify;changed:()=>void;
  }=$props();
  const type=$derived(widget.type);
  const key=(option:string,fallback=option)=>String(options[option]||fallback);
  const label=(r:Values)=>display(r[key('label','title')] ?? r.name ?? r.title ?? r.id);
  const group=(r:Values)=>String(r[key('group','status')] ?? '未設定');
  let selected=$state.raw<Values>();
  let selectedID=$state('');
  function selectRow(row: Values){
    selectedID=records[rows.indexOf(row)]?.id ?? '';
    selected=row;
  }
  let editing=$state<RecordItem>();
  const target=$derived(collections.find(c=>c.slug===editing?.collection));
  const lanes=$derived([...new Set([...(Array.isArray(options.lanes)?options.lanes.map(String):[]),...rows.map(group)])]);
  let drag=$state<number>(),busy=$state(false);
  async function move(i:number,lane:string){
    const record=records[i];
    if(!record || busy || !editable || group(record.data)===lane)return;
    const data={...record.data};
    const field=key('group','status');
    if(lane==='未設定')delete data[field];else data[field]=lane;
    busy=true;
    try {
      await api('/collections/'+record.collection+'/records/'+record.id,'PUT',{data,revision:record.revision});
      changed();notify('ステータスを更新しました');
    } catch(e){notify(errorMessage(e))}
    finally{busy=false;drag=undefined}
  }
  const matrix=$derived.by(()=>{
    const buckets=new Map<string,Map<string,number>>();
    const names=new Set<string>();
    if(type==='pivot')for(const row of rows){
      const a=display(row[key('row')]),b=display(row[key('column')]);
      const count=options.value?Number(row[key('value')] ?? 0):1;
      const values=buckets.get(a)??new Map<string,number>();
      if(Number.isFinite(count))values.set(b,(values.get(b)??0)+count);
      buckets.set(a,values);names.add(b);
    }
    return {buckets,cols:[...names].sort()};
  });
  const tasks=$derived.by(()=>{
    if(type!=='gantt')return [];
    return rows.flatMap(row=>{
      const start=Date.parse(String(row[key('start')]));
      const end=Date.parse(String(row[key('end')]??row[key('start')]));
      return Number.isFinite(start)&&end>=start?[{row,start,end:end+86400000}]:[];
    });
  });
  const first=$derived(Math.min(...tasks.map(t=>t.start)));
  const last=$derived(Math.max(...tasks.map(t=>t.end)));
  const tree=$derived.by(()=>{
    if(type!=='tree')return [];
    const ids=rows.map((row,i)=>String(row[key('key','id')]??records[i]?.id??i));
    const children=new Map<number,number[]>();
    for(const [i,row] of rows.entries()){
      const parent=ids.indexOf(String(row[key('parent')]));
      const a=children.get(parent)??[];a.push(i);children.set(parent,a);
    }
    const visited=new Set<number>();
    function visit(i:number,level:number): Branch{
      visited.add(i);
      const nodes:Branch[]=[];
      if(level<32)for(const n of children.get(i)??[])if(!visited.has(n))nodes.push(visit(n,level+1));
      return {item:rows[i],nodes};
    }
    const roots:Branch[]=[];
    for(const i of [...children.get(-1)??[],...rows.keys()])if(!visited.has(i))roots.push(visit(i,0));
    return roots;
  });
  type Branch={item:Values;nodes:Branch[]};
  const sum=(nums:number[])=>nums.reduce((a,b)=>a+b,0).toLocaleString(undefined,{maximumFractionDigits:5});
</script>

{#snippet card(row:Values)}
  {@const image=attachment(row[key('image','cover')])}
  <button type="button" class="tile" onclick={()=>selectRow(row)}>
    {#if image && imageFile(image)}
      <img loading="lazy" src={urlFor(image)+'?preview=1'} alt={image.name}/>
    {:else if type==='gallery'}
      <span class="placeholder">{label(row).slice(0,1)}</span>
    {/if}
    {#if options.group && type!=='kanban'}<small class="tag">{group(row)}</small>{/if}
    <strong>{label(row)}</strong>
    {#if row[key('detail','description')]!=null}<small>{display(row[key('detail','description')])}</small>{/if}
    {#if options.progress}<progress max="100" value={Number(row[key('progress')])||0}></progress>{/if}
  </button>
{/snippet}

{#snippet branches(nodes:Branch[])}
  <ul>{#each nodes as node}
    <li>{#if node.nodes.length}
      <details open><summary>{label(node.item)}</summary>{@render branches(node.nodes)}</details>
    {:else}<button type="button" onclick={()=>selectRow(node.item)}>{label(node.item)}</button>{/if}</li>
  {/each}</ul>
{/snippet}

{#if !rows.length && !(type==='kanban' && lanes.length)}
  <div class="table-empty">データがありません</div>
{:else if type==='cards'||type==='gallery'}
  <div class="cards">{#each rows as row}{@render card(row)}{/each}</div>
{:else if type==='tree'}
  {@render branches(tree)}
{:else if type==='kanban'}
  <div class="lanes">
    {#each lanes as lane}
      <section class="lane" aria-label={lane} ondragover={e=>e.preventDefault()} ondrop={e=>{e.preventDefault();if(drag!=null)void move(drag,lane)}}>
        <header><strong>{lane}</strong><span>{rows.filter(r=>group(r)===lane).length}</span></header>
        {#each rows as row,i}
          {#if group(row)===lane}
            <div class="ticket" role="group" draggable={editable&&!busy} ondragstart={e=>{drag=i;e.dataTransfer?.setData('text/plain',String(i))}} ondragend={()=>drag=undefined}>
              {@render card(row)}
              {#if editable}
                <select aria-label={label(row)+' の移動先'} disabled={busy} value={lane} onchange={e=>{void move(i,e.currentTarget.value);e.currentTarget.value=lane}}>
                  {#each lanes as l}<option>{l}</option>{/each}
                </select>
              {/if}
            </div>
          {/if}
        {/each}
      </section>
    {/each}
  </div>
{:else if type==='gantt'}
  {#if tasks.length}
    <div class="scale"><span>{new Date(first).toISOString().slice(0,10)}</span><span>{new Date(last-86400000).toISOString().slice(0,10)}</span></div>
    {#each tasks as t}
      <button type="button" class="task" onclick={()=>selectRow(t.row)} title={label(t.row)+' '+t.row[key('start')]+' 〜 '+(t.row[key('end')]??'')}>
        <span>{label(t.row)}</span>
        <span class="track"><span class="bar" style:left={(t.start-first)*100/(last-first)+'%'} style:width={(t.end-t.start)*100/(last-first)+'%'}><i style:width={Math.min(100,Math.max(0,Number(t.row[key('progress')])||0))+'%'}></i></span></span>
      </button>
    {/each}
  {:else}<p>開始日・終了日の項目を確認してください。</p>{/if}
{:else if type==='pivot'}
  <div class="table-scroll"><table>
    <thead><tr><th>{key('row')}</th>{#each matrix.cols as col}<th>{col}</th>{/each}<th>合計</th></tr></thead>
    <tbody>{#each [...matrix.buckets] as [name,vals]}<tr><th>{name}</th>{#each matrix.cols as col}<td>{vals.get(col)?.toLocaleString()??'—'}</td>{/each}<td>{sum([...vals.values()])}</td></tr>{/each}</tbody>
    <tfoot><tr><th>合計</th>{#each matrix.cols as col}<td>{sum([...matrix.buckets.values()].map(r=>r.get(col)??0))}</td>{/each}<td>{sum([...matrix.buckets.values()].flatMap(r=>[...r.values()]))}</td></tr></tfoot>
  </table></div>
{:else}
  {#await import('./AnalysisChart.svelte') then module}
    <module.default {type} {options} {rows} {lookup} />
  {/await}
{/if}

{#if selected}
  {@const file=attachment(selected[key('image','cover')])}
  <Dialog title={label(selected)} close={()=>selected=undefined}>
    {#if file && imageFile(file)}<img src={urlFor(file)+'?preview=1'} alt={file.name} style="max-height:45vh" />{/if}
    {@const record=records.find(r=>r.id===selectedID)}
    {#if editable && record}<button type="button" class="button button-primary" onclick={()=>{editing=record;selected=undefined}}>レコードを編集</button>{/if}
    <dl>{#each Object.entries(selected) as [k,v]}
      {@const f=attachment(v)}
      <dt>{String((options.labels as Values)?.[k] ?? k)}</dt><dd>{#if f}<a href={urlFor(f)} download={f.name}>{f.name}</a>{:else}{display(v)}{/if}</dd>
    {/each}</dl>
  </Dialog>
{/if}

{#if editing && target}
  <RecordEditor record={editing} collection={target} saved={()=>{changed();notify('保存しました')}} close={()=>editing=undefined}/>
{/if}

<style>
  .cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,164px),1fr));gap:10px}
  .tile,.ticket{display:flex;flex-direction:column;align-items:stretch;gap:5px;overflow-wrap:anywhere;min-width:0;text-align:left;border-radius:10px;background:var(--surface);border:1px solid var(--line);padding:11px}
  button,summary{cursor:pointer}
  .tile:hover,.ticket:hover,.task:hover{background:var(--surface-subtle);border-color:var(--green)}
  .tile strong{font-size:14px}
  small,dt,.scale{color:var(--muted);font-size:12px}
  .tag,header span{background:var(--surface-subtle);border:1px solid var(--line);padding:2px 7px;border-radius:8px;align-self:flex-start;font-size:11px}
  img,.placeholder{display:block;width:100%;height:165px;object-fit:contain;border-radius:6px;background:var(--surface-subtle);margin-bottom:5px}
  .placeholder{display:grid;place-items:center;background:linear-gradient(140deg,#19485b,#357e75);font:48px serif;color:white}
  .lanes{display:flex;gap:10px;min-height:100%;overflow:auto}
  .lane{flex:1 0 170px;min-width:0;background:var(--surface-subtle);padding:10px;border-radius:10px;border-top:3px solid #439681}
  .lane:nth-child(3n+2){border-color:#5383c5}
  .lane:nth-child(3n){border-color:#d5993a}
  header,.scale{display:flex;align-items:center;justify-content:space-between;gap:6px}
  header{font-size:13px}
  .ticket{margin-top:9px;cursor:grab}
  .ticket .tile{padding:0;border:none}
  .ticket select{height:30px;padding-block:2px;font-size:12px}
  progress{width:100%;height:7px;accent-color:var(--green)}
  ul{padding-left:13px;border-left:1px solid var(--line);margin:5px;list-style:none}
  li{padding:4px;overflow-wrap:anywhere}
  .scale{margin-left:33%}
  .task{display:grid;grid-template-columns:32% minmax(0,1fr);gap:1%;width:100%;padding-block:9px;align-items:center;text-align:left;border-bottom:1px solid var(--line);font-size:13px}
  .track,.bar,i{display:block;height:15px;border-radius:4px}
  .track{position:relative;background:var(--surface-subtle)}
  .bar{position:absolute;min-width:3px;background:#6ab8a5}
  i{background:#167963}
  tfoot{font-weight:bold}
  dd{overflow-wrap:anywhere;margin-bottom:8px;white-space:pre-wrap}
</style>