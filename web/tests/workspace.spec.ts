import { expect, test } from '@playwright/test';

test('set up a workspace, edit records, search, build a dashboard, and install a template', async ({ page }) => {
  const bootstrap = process.env.HUB_TEST_BOOTSTRAP;
  if (!bootstrap) throw new Error('HUB_TEST_BOOTSTRAP must match the disposable server’s bootstrap token.');
  const email = 'playwright@example.com';
  const password = 'playwright-password-2026';
  const key = Date.now().toString(36);

  await page.goto('/', { waitUntil: 'domcontentloaded' });
  const setup = page.getByRole('heading', { name: '初回セットアップ' });
  const login = page.getByRole('heading', { name: 'ログイン' });
  await expect(setup.or(login)).toBeVisible();
  if (await setup.isVisible()) await page.getByLabel('初回設定トークン').fill(bootstrap);
  await page.getByLabel('メールアドレス').fill(email);
  await page.getByLabel('パスワード').fill(password);
  await page.getByRole('button', { name: /管理者を作成|ログイン/ }).click();
  await expect(page.getByRole('heading', { name: '概要', exact: true })).toBeVisible();

  await page.getByRole('button', { name: 'コレクションを作成' }).first().click();
  let dialog = page.getByRole('dialog');
  await dialog.getByLabel('名前').fill(`検証コレクション ${key}`);
  await dialog.getByLabel('識別子').fill(`projects-${key}`);
  await dialog.getByRole('button', { name: '作成', exact: true }).click();
  await expect(page.getByRole('heading', { name: `検証コレクション ${key}` })).toBeVisible();

  await page.getByRole('button', { name: 'レコードを追加' }).click();
  dialog = page.getByRole('dialog');
  await dialog.getByLabel('タイトル').fill(`検証レコード ${key}`);
  await dialog.getByLabel('状態').fill('確認中');
  await dialog.getByRole('button', { name: '追加', exact: true }).click();
  await expect(page.getByRole('cell', { name: `検証レコード ${key}` })).toBeVisible();
  await page.getByRole('button', { name: 'レコードを編集' }).click();
  await page.getByRole('dialog').getByLabel('状態').fill('確認済み');
  await page.getByRole('dialog').getByRole('button', { name: '保存', exact: true }).click();
  await expect(page.getByRole('cell', { name: '確認済み' })).toBeVisible();

  await page.getByRole('button', { name: '横断検索' }).click();
  dialog = page.getByRole('dialog');
  await dialog.getByLabel('検索語').fill(`検証レコード ${key}`);
  await dialog.getByRole('button', { name: '検索', exact: true }).click();
  await dialog.getByRole('link', { name: new RegExp(`検証レコード ${key}`) }).click();
  await expect(page.getByRole('dialog').getByRole('heading', { name: 'レコードの詳細' })).toBeVisible();
  await expect(page.getByRole('dialog').getByText('確認済み', { exact: false })).toBeVisible();
  await page.getByRole('dialog').getByRole('button', { name: '閉じる' }).click();

  await page.getByRole('navigation', { name: 'メインメニュー' }).getByRole('link', { name: 'ダッシュボード', exact: true }).click();
  await page.getByRole('button', { name: 'ダッシュボードを作成' }).first().click();
  dialog = page.getByRole('dialog');
  await dialog.getByLabel('名前').fill(`検証ボード ${key}`);
  await dialog.getByLabel('識別子').fill(`board-${key}`);
  await dialog.getByRole('button', { name: '作成', exact: true }).click();
  await expect(page.getByRole('heading', { name: `検証ボード ${key}` })).toBeVisible();
  await page.getByRole('button', { name: 'ウィジェットを追加' }).click();
  dialog = page.getByRole('dialog');
  await dialog.getByLabel('表示形式').selectOption('markdown');
  await dialog.getByLabel('タイトル').fill('共有ノート');
  await dialog.getByLabel('表示オプション JSON').fill(JSON.stringify({ markdown: '## 記録を確認できました' }));
  await dialog.getByRole('button', { name: '適用' }).click();
  await page.getByRole('button', { name: '配置を保存' }).click();
  await expect(page.getByRole('heading', { name: '記録を確認できました' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: '記録を確認できました' })).toBeVisible();

  await page.getByRole('navigation', { name: 'メインメニュー' }).getByRole('link', { name: 'テンプレート' }).click();
  await page.getByRole('button', { name: /OwnTracks 位置情報/ }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'テンプレートを導入' }).click();
  await expect(page.getByRole('status')).toContainText('テンプレートを導入しました');
});
