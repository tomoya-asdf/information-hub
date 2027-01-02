import type {Widget} from './api';
import type {Workspace} from './designer.svelte';
export const layouts: Record<string,string> = {"tabs":"タブコンテナ","group":"グループボックス","split":"分割ペイン","modal":"モーダルダイアログ","accordion":"アコーディオン","wizard":"ウィザード","responsive":"レスポンシブコンテナ"};
export const visualizations: Record<string,string> = {"cards":"カードリスト","tree":"ツリービュー","kanban":"カンバンボード","gantt":"ガントチャート","pivot":"ピボットテーブル","gauge":"ゲージメーター","graph":"リレーショングラフ","gallery":"ギャラリービュー","scatter":"散布図・回帰分析","heatmap":"時間帯ヒートマップ"};
export const isLayout = (w:Widget)=>Object.hasOwn(layouts,w.type);
export function childIDs(w: Widget):string[] {
  return isLayout(w) && Array.isArray(w.options?.children) ? w.options.children.map(String) : [];
}

export const viewFields:Record<string,Record<string,string>>={
  cards:{label:'見出し',detail:'説明',group:'分類',image:'画像'},
  gallery:{label:'見出し',image:'画像',detail:'説明',group:'分類'},
  tree:{label:'表示名',key:'ID 列',parent:'親 ID 列'},
  kanban:{label:'カード名',group:'ステータス',detail:'説明',image:'画像'},
  gantt:{label:'項目名',start:'開始日',end:'終了日',progress:'進捗率（%）'},
  gauge:{value:'数値',unit:'単位',max:'上限値',maxField:'参照先の目標列',lookup:'参照コレクション'},
  pivot:{row:'行',column:'列',value:'合計列（空欄は件数）'},
  graph:{source:'始点',target:'終点',label:'始点の表示名'},
  scatter:{x:'X 軸',y:'Y 軸',label:'項目名'},
  heatmap:{date:'日時',zone:'タイムゾーン',value:'合計列（空欄は件数）',hour:'集計済みの時間列',weekday:'集計済みの曜日列'},
};
export type Rule={widget:string;field:string;op:string;endWidget?:string;timezone?:string};
export function conditions(rules:Rule[],ws:Workspace){
  const value=(id?:string)=>{
    const source=ws.widgets.find(w=>w.id===id);
    return source ? ws.value(source) : undefined;
  };
  const filters=[];
  for(const r of rules){
    const v=value(r.widget);
    if(v==null||v===''||(Array.isArray(v)&&!v.length)) continue;
    if(r.op==='dateRange'){
      const end=value(r.endWidget);
      if(!end||String(v)>String(end))return {error:'終了日には開始日以降を指定してください',filters:[]};
      filters.push({field:r.field,op:r.op,value:{preset:'range',day:v,end,timezone:r.timezone||'Asia/Tokyo'}});
    }else filters.push({field:r.field,op:Array.isArray(v)?'in':r.op,value:v});
  }
  return {filters,error:''};
}
