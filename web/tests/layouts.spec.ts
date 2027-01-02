import {test,expect} from '@playwright/test';

test('containers share a board and expose navigation and analysis views',async({page})=>{
  const definitions=[
    ['tabs','tabs',{children:['group','split']}],
    ['group','group',{children:['wizard']}],
    ['split','split',{children:['accordion','graph']}],
    ['wizard','wizard',{children:['list','tree']}],
    ['accordion','accordion',{children:['tasks','pivot']}],
    ['list','cards',{label:'title'}],
    ['tree','tree',{label:'title',parent:'parent'}],
    ['tasks','gantt',{label:'title',start:'start',end:'end'}],
    ['pivot','pivot',{row:'title',column:'parent'}],
    ['graph','graph',{source:'id',target:'parent'}],
  ] as const;
  const widgets=definitions.map(([id,type,options],index)=>({id,type,title:id,x:0,y:index*10,w:12,h:10,options,...(index>=5?{collection:'tasks'}:{})}));
  const data=[
    {id:'parent',title:'親項目',start:'2026-12-25',end:'2026-12-31'},
    {id:'child',title:'子項目',parent:'parent',start:'2026-12-25',end:'2026-12-27'}
  ];
  const routes:Record<string,unknown>={
    setup:{configured:true},me:{role:'viewer',email:'view@example.net'},pages:[{slug:'sample',name:'ページ',widgets}],
    collections:[],queries:[],sources:[],query:{records:data.map(row=>({id:row.id,data:row})),groups:[],total:2}
  };
  await page.route('**/api/v1/**',route=>{
    const path=new URL(route.request().url()).pathname.split('/').pop()!;
    return path==='events'?route.fulfill({status:204}):route.fulfill({json:routes[path]??[]});
  });
  await page.goto('/#dashboards/sample');
  await expect(page.locator('.grid-stack-item')).toHaveCount(1);
  await expect(page.locator('.tile:visible')).toHaveCount(2);
  await page.getByRole('button',{name:'次へ'}).click();
  await expect(page.locator('summary:visible')).toHaveText('親項目');
  await page.getByRole('button',{name:'split',exact:true}).click();
  await expect(page.getByRole('slider')).toBeVisible();
  await expect(page.locator('.task:visible')).toHaveCount(2);
  await page.getByText('pivot',{exact:true}).click();
  await expect(page.locator('tfoot:visible')).toContainText('合計');
  await expect(page.locator('canvas:visible').first()).toBeVisible({timeout:20000});
});