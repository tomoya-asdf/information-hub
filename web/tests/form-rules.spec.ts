import { test, expect } from '@playwright/test';
import { fill, initial, sources, type Fields } from '../src/lib/forms';

test('初期値と今日の日付を設定し、計算列への上書きを防ぐ', () => {
 const fields: Fields={qty:{default:1},day:{'x-default':'today'},total:{'x-formula':'row.qty * row.price'}};
 expect(initial(fields)).toMatchObject({qty:1,day:expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/)});
 const [source] = sources({'x-sources':[{field:'name',copy:{total:'price'},detail:[]}]});
 expect(fill(fields,{},'name',source,{name:'a',price:1})).toEqual({name:'a'});
});

test('連動入力はコピー元にない値を消し、無関係な欄は保持する', () => {
  const [source] = sources({'x-sources':[{field:'name',collection:'items',copy:{price:'unit'},detail:[]}]});
  expect(fill({item:{},price:{},qty:{}},{qty:2,price:30},'item',source,{name:'茶'}))
    .toEqual({item:'茶',qty:2});
});
