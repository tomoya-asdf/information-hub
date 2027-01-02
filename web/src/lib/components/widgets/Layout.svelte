<script lang="ts">
  import type {Snippet} from 'svelte';
  import type {Widget} from '$lib/api';
  import Dialog from '../Dialog.svelte';
  let {widget,items,content}:{widget:Widget;items:Widget[];content:Snippet<[Widget]>}=$props();
  const type=$derived(widget.type);
  let index=$state(0),open=$state(false),ratio=$state(50);
  const vertical=$derived(widget.options?.vertical===true);
</script>

{#snippet panel(item:Widget,caption=true)}
  <div class="nested widget-card" data-type={item.type}>
    {#if caption}<h4>{item.title}</h4>{/if}
    <div class="nested-body">{@render content(item)}</div>
  </div>
{/snippet}
{#if !items.length}
  <p>設定から配置するウィジェットを選んでください。</p>
{:else if type==='modal'}
  <button type="button" class="button button-primary" onclick={()=>open=true}>{widget.options?.label ?? widget.title}を開く</button>
  {#if open}<Dialog title={widget.title} close={()=>open=false} wide>
    <div class="panels">{#each items as item}{@render panel(item)}{/each}</div>
  </Dialog>{/if}
{:else if type==='tabs'||type==='wizard'}
  <div class="navigation">
    {#if type==='tabs'}
      <div class="switches">{#each items as item,i}
        <button type="button" class:chosen={index===i} aria-pressed={index===i} onclick={()=>index=i}>{item.title}</button>
      {/each}</div>
    {:else}
      <div class="switches">
        <button type="button" disabled={!index} onclick={()=>index--}>戻る</button>
        <strong>{index+1} / {items.length}　{items[index]?.title}</strong>
        <button type="button" class="chosen" onclick={()=>index=(index+1)%items.length}>{index===items.length-1?'最初へ':'次へ'}</button>
      </div>
      <progress value={index+1} max={items.length}></progress>
    {/if}
    {#each items as item,i}<div hidden={index!==i} class="pane">{@render panel(item,false)}</div>{/each}
  </div>
{:else if type==='accordion'}
  {#each items as item,i}
    <details open={i===0}><summary>{item.title}</summary>{@render panel(item,false)}</details>
  {/each}
{:else if type==='split'}
  <input type="range" min="15" max="85" aria-label="ペインの分割位置" bind:value={ratio}/>
  <div class="split" class:vertical style:--ratio={ratio+'%'}>
    <div>{@render panel(items[0])}</div>
    <div>{#each items.slice(1) as item}{@render panel(item)}{/each}</div>
  </div>
{:else}
  <div class="panels" class:responsive={type==='responsive'} style:--width={Math.max(110,Number(widget.options?.minWidth)||210)+'px'}>
    {#each items as item}{@render panel(item)}{/each}
  </div>
{/if}

<style>
  .panels,.split{display:grid;gap:10px;grid-template-columns:minmax(0,1fr)}
  .responsive{grid-template-columns:repeat(auto-fit,minmax(min(100%,var(--width)),1fr))}
  .nested{min-width:0;border:0;border-radius:8px;background:var(--surface-subtle);padding:9px;gap:6px;overflow:auto}
  .nested-body{min-height:0;flex:1;overflow:auto}
  .nested:has(:global(canvas)),.nested[data-type=chart],.nested[data-type=map],.nested[data-type=gauge],.nested[data-type=heatmap],.nested[data-type=scatter],.nested[data-type=graph]{min-height:230px}
  .nested[data-type=table]{max-height:420px}
  h4,summary{font-size:13px;font-weight:600}
  summary{padding:10px 6px;cursor:pointer}
  details{border-bottom:1px solid var(--line)}
  .navigation{display:flex;height:100%;flex-direction:column;gap:6px;min-width:0}
  .pane{flex:1;min-height:0;overflow:auto}
  .pane .nested{height:100%;max-height:none;background:var(--surface);padding:2px}
  .switches{display:flex;align-items:center;gap:5px;overflow:auto;flex:none;font-size:13px;white-space:nowrap}
  .switches button{cursor:pointer;border-radius:8px;border:1px solid var(--line);padding:6px 12px}
  .switches .chosen{background:var(--green);color:white;border-color:transparent}
  .switches button:disabled{opacity:.45}
  progress,input{width:100%;accent-color:var(--green);height:12px;flex:none}
  .split{height:calc(100% - 32px);grid-template-columns:calc(var(--ratio) - 5px) minmax(0,1fr);grid-template-rows:minmax(0,1fr)}
  .split.vertical{grid-template-columns:1fr;grid-template-rows:calc(var(--ratio) - 5px) minmax(0,1fr)}
  .split > div{overflow:auto;min-width:0}
  .split .nested:only-child{height:100%}
</style>