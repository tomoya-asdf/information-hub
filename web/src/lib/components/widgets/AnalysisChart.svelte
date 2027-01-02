<script lang="ts">
  import {onMount} from 'svelte';
  import {init,use,type EChartsType} from 'echarts/core';
  import {GaugeChart,ScatterChart,LineChart,HeatmapChart,GraphChart} from 'echarts/charts';
  import {GridComponent,TitleComponent,TooltipComponent,VisualMapComponent} from 'echarts/components';
  import {CanvasRenderer} from 'echarts/renderers';
  import type {Values} from '$lib/forms';

  use([GaugeChart,ScatterChart,LineChart,HeatmapChart,GraphChart,GridComponent,TitleComponent,TooltipComponent,VisualMapComponent,CanvasRenderer]);
  let {type,options,rows,lookup}:{type:string;options:Values;rows:Values[];lookup:Values}=$props();
  let el:HTMLDivElement;
  let chart=$state.raw<EChartsType>();
  let ink=$state(''), muted=$state(''), problem=$state('');
  const key=(name:string)=>String(options[name]||name);
  const days=['日','月','火','水','木','金','土'];
  onMount(()=>{
    const resize=new ResizeObserver(()=>{
      if(!el.clientWidth||!el.clientHeight)return;
      if(!chart)chart=init(el);
      else chart.resize();
    });
    const colors=()=>{
      const css=getComputedStyle(el);
      ink=css.getPropertyValue('--ink').trim();
      muted=css.getPropertyValue('--muted').trim();
    };
    const theme=new MutationObserver(colors);theme.observe(document.documentElement,{attributes:true,attributeFilter:['data-theme']});
    colors();resize.observe(el);
    return ()=>{theme.disconnect();resize.disconnect();chart?.dispose()};
  });

  function series():Values{
    if(type==='gauge'){
      const n=Number(rows[0]?.[key('value')]??0);
      const max=Number(lookup[key('maxField')]??options.max??100);
      if(!Number.isFinite(n)||!Number.isFinite(max)||max<=0)throw Error('数値と上限を確認してください');
      const color=n>max?'#d68b32':'#29967c';
      return {series:[{type:'gauge',min:0,max,radius:'91%',center:['50%','57%'],startAngle:210,endAngle:-30,
        axisLine:{lineStyle:{width:14,color:[[1,'#9baeba42']]}},progress:{show:true,roundCap:true,width:14,itemStyle:{color}},
        pointer:{show:false},axisTick:{show:false},splitLine:{show:false},axisLabel:{show:false},
        title:{color:muted,fontSize:13,offsetCenter:[0,'34%']},
        detail:{color:ink,fontSize:23,fontWeight:650,offsetCenter:[0,'-2%'],formatter:()=>n.toLocaleString()+' '+String(options.unit??'')},
        data:[{value:n,name:Math.round(n/max*100)+'%   /   '+max.toLocaleString()}]}]};
    }
    if(type==='graph'){
      const nodes=new Map<string,string>();
      const edges=[];
      for(const row of rows){
        const a=row[key('source')],b=row[key('target')];
        if(a==null||b==null)continue;
        for(const target of Array.isArray(b)?b:[b]){
          const s=String(a),t=String(target);
          nodes.set(s,String(row[key('label')]??s));if(!nodes.has(t))nodes.set(t,t);
          edges.push({source:s,target:t});
        }
      }
      if(!edges.length)throw Error('始点と終点の項目を指定してください');
      return {series:[{type:'graph',layout:'circular',roam:true,draggable:true,symbolSize:20,
        edgeSymbol:['none','arrow'],edgeSymbolSize:8,lineStyle:{color:'#749db3',curveness:0.15,width:2},
        label:{show:true,color:ink,position:'bottom',overflow:'truncate',width:110},
        emphasis:{focus:'adjacency'},data:[...nodes].map(([id,name])=>({id,name})),links:edges}]};
    }
    if(type==='scatter'){
      const pairs=rows.filter(r=>r[key('x')]!=null&&r[key('y')]!=null).map(r=>({name:String(r[key('label')]??''),value:[Number(r[key('x')]),Number(r[key('y')])]})).filter(p=>p.value.every(Number.isFinite));
      if(!pairs.length)throw Error('数値の X・Y 列を指定してください');
      let x=0,y=0,xx=0,xy=0,yy=0;
      for(const p of pairs){x+=p.value[0];y+=p.value[1]}
      x/=pairs.length;y/=pairs.length;
      for(const p of pairs){const a=p.value[0]-x,b=p.value[1]-y;xx+=a*a;xy+=a*b;yy+=b*b}
      const slope=xy/xx,intercept=y-slope*x;
      const xs=pairs.map(p=>p.value[0]);
      const fit=xx?[Math.min(...xs),Math.max(...xs)].map(v=>[v,v*slope+intercept]):[];
      const text=xx?'y = '+slope.toFixed(3)+'x '+(intercept<0?'−':'+')+' '+Math.abs(intercept).toFixed(2)+'    R² '+(yy?(xy*xy/(xx*yy)).toFixed(3):'—'):'回帰には異なるX値が必要です';
      return {title:{text,textStyle:{color:muted,fontSize:12}},grid:{left:52,right:26,top:42,bottom:33},
        xAxis:{type:'value',scale:true,axisLabel:{color:muted}},yAxis:{type:'value',scale:true,axisLabel:{color:muted}},
        series:[{type:'scatter',symbolSize:10,data:pairs,color:'#26967e'},{type:'line',symbol:'none',data:fit,color:'#e5973e',silent:true}]};
    }
    const formatter=new Intl.DateTimeFormat('en-US',{timeZone:String(options.zone||'Asia/Tokyo'),hourCycle:'h23',hour:'2-digit',weekday:'short'});
    const bins=Array<number>(168).fill(0);
    for(const row of rows){
      let day=Number(row[key('weekday')]),hour=Number(row[key('hour')]);
      if(!options.weekday||!options.hour){
        const stamp=Date.parse(String(row[key('date')]));
        if(!Number.isFinite(stamp))continue;
        const parts=formatter.formatToParts(stamp);
        day=['Sun','Mon','Tue','Wed','Thu','Fri','Sat'].indexOf(parts.find(p=>p.type==='weekday')?.value??'');
        hour=Number(parts.find(p=>p.type==='hour')?.value);
      }
      const n=options.value?Number(row[key('value')]):1;
      if(Number.isInteger(day)&&Number.isInteger(hour)&&day>=0&&day<7&&hour>=0&&hour<24&&Number.isFinite(n))bins[day*24+hour]+=n;
    }
    return {grid:{top:8,left:30,right:10,bottom:63},
      xAxis:{type:'category',data:Array.from({length:24},(_,i)=>i+'時'),axisLabel:{color:muted}},
      yAxis:{type:'category',data:days,axisLabel:{color:muted},inverse:true},
      visualMap:{min:0,max:Math.max(...bins,1),orient:'horizontal',left:'center',bottom:0,text:['多','少'],textStyle:{color:muted},inRange:{color:['#e9f3ef','#88d2bb','#207b6f','#124355']}},
      tooltip:{renderMode:'richText',formatter:(p:{data:number[]})=>days[p.data[1]]+'曜 '+p.data[0]+'時台   '+p.data[2]},
      series:[{type:'heatmap',itemStyle:{borderColor:'#ffffff55',borderWidth:1},data:bins.map((v,i)=>[i%24,Math.floor(i/24),v])}]};
  }
  $effect(()=>{
    if(!chart)return;
    try{
      chart.setOption({animation:false,textStyle:{color:ink},tooltip:{renderMode:'richText',confine:true},...series()},true);
      problem='';
    } catch(e){chart.clear();problem=e instanceof Error?e.message:'表示設定を確認してください'}
  });
</script>
{#if problem}<p class="error-box">{problem}</p>{/if}
<div bind:this={el} role="img" aria-label={type} style="height:100%;min-height:145px;width:100%"></div>