import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

// Opt in only against an isolated, empty test database.
test('テンプレートから体重と食事を記録し、候補と集計を確認', async ({page}) => {
  const file = process.env.HUB_DIARY_TEMPLATE;
  const token = process.env.HUB_BOOTSTRAP_TOKEN;
  test.skip(!file || !token, '専用のテスト環境が必要です');
  page.setDefaultTimeout(6500);
  const setup = await page.request.post('/api/v1/setup',{data:{
    email:'test@example.com', password:'local-test-password', token
  }});
  expect(setup.status()).toBe(201);
  await page.goto('/#templates');
  const button = (name:string) => page.getByRole('button',{name,exact:true});
  await button('テンプレートを作成').click();
  await button('次へ').click();
  await page.getByLabel('JSON',{exact:true}).fill(readFileSync(file!, 'utf8'));
  await button('保存').click();
  await page.getByRole('button',{name:/体重・食事管理/}).click();
  await button('テンプレートを導入').click();
  const form = (name:string) => page.getByRole('form',{name,exact:true});
  const weigh = form('体重'), food = form('食品マスタ'), meal = form('食事');
  await expect(weigh.getByLabel('日付')).toHaveValue(/^\d{4}-\d{2}-\d{2}$/);
  await weigh.getByLabel('体重（kg）').fill('65.4');
  await button('体重を登録').click();
  await expect(page.locator('.widget-stat strong')).toHaveText('65.4');
  await expect(page.locator('.chart-canvas canvas').first()).toBeVisible();
  await food.getByLabel('食品名').fill('テスト食品');
  await food.getByLabel('1食の熱量').fill('120');
  await button('食品マスタを登録').click();
  await expect(food.getByLabel('食品名')).toHaveValue('');
  await page.setViewportSize({width:390,height:844});
  await meal.getByLabel('区分').selectOption({label:'昼食'});
  await button('履歴・候補から入力').click();
  await meal.getByRole('button',{name:/マスタ.*テスト食品/}).click();
  await meal.getByLabel('数量').fill('1.5');
  await expect(meal.getByLabel('合計 熱量')).toHaveValue('180');
  await button('食事を登録').click();
  await expect(meal.getByLabel('食品名')).toHaveValue('');
  await expect(meal.getByLabel('数量')).toHaveValue('1');
  await button('履歴・候補から入力').click();
  await meal.getByRole('button',{name:/履歴.*テスト食品/}).click();
  await expect(meal.getByLabel('合計 熱量')).toHaveValue('120');
  await button('食事を登録').click();
  await expect(page.getByRole('cell',{name:'300',exact:true})).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect((await meal.boundingBox())!.width).toBeGreaterThan(260);
});
