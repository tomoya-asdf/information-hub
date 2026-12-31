import { test, expect } from '@playwright/test';
import { calculate, fill, initial, sources, type Fields } from '../src/lib/forms';

test('入力が欠けた計算結果をクリアし、依存順に再計算する', () => {
  const fields: Fields = {
    total: {'x-calc': {op:'add', left:'subtotal', right:'tax'}},
    subtotal: {'x-calc': {op:'multiply', left:'qty', right:'price', decimals:2}},
    qty: {default:1}, price:{}, tax:{default:0}, day:{'x-default':'today'}
  };
  expect(initial(fields)).toMatchObject({qty:1,tax:0,day:expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/)});
  expect(calculate(fields,{qty:3,price:2.12,tax:1,total:999})).toMatchObject({subtotal:6.36,total:7.36});
  expect(calculate(fields,{qty:3,tax:1,total:999})).toEqual({qty:3,tax:1});
  fields.tax = {'x-calc': {op:'subtract',left:'total',right:'subtotal'}};
  expect(() => calculate(fields,{})).toThrow(/循環/);
  fields.tax = {'x-calc': {op:'divide',left:'price',right:'qty'}};
  expect(() => calculate(fields,{qty:0,price:1})).toThrow(/計算できません/);
});

test('連動入力はコピー元にない値を消し、無関係な欄は保持する', () => {
  const [source] = sources({'x-sources':[{field:'name',collection:'items',copy:{price:'unit'},detail:[]}]});
  expect(fill({item:{},price:{},qty:{}},{qty:2,price:30},'item',source,{name:'茶'}))
    .toEqual({item:'茶',qty:2});
});
