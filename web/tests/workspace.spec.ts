import { expect, test } from '@playwright/test';
import pkg from '../../package.json' with { type: 'json' };

test('set up a workspace, edit records, search, build a dashboard, and install a template', async ({ page }) => {
  const bootstrap = process.env.HUB_TEST_BOOTSTRAP;
  if (!bootstrap) throw new Error('HUB_TEST_BOOTSTRAP must match the disposable server’s bootstrap token.');
  const email = 'playwright@example.com';
  const password = 'playwright-password-2026';
  const key = Date.now().toString(36);

  await page.goto('/', { waitUntil: 'domcontentloaded' });
  await expect(page).toHaveTitle('Information Hub');
  const favicon = page.locator('link[rel="icon"]');
  await expect(favicon).toHaveJSProperty('href', new URL('/favicon.png', page.url()).href);
  const iconResponse = await page.request.get('/favicon.png');
  expect(iconResponse.ok()).toBe(true);
  expect(iconResponse.headers()['content-type']).toContain('image/png');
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
  await dialog.getByText('画像・ファイル列を追加').click();
  await dialog.getByLabel('列形式').selectOption('file');
  await dialog.getByLabel('列キー').fill('document');
  await dialog.getByLabel('列の表示名').fill('添付資料');
  await dialog.getByRole('button',{name:'定義に追加'}).click();
  await dialog.getByRole('button', { name: '作成', exact: true }).click();
  await expect(page.getByRole('heading', { name: `検証コレクション ${key}` })).toBeVisible();

  await page.getByRole('button', { name: 'レコードを追加' }).click();
  dialog = page.getByRole('dialog');
  await dialog.getByLabel('タイトル').fill(`検証レコード ${key}`);
  await dialog.getByLabel('状態').fill('確認中');
  await dialog.getByLabel('添付資料').setInputFiles({name:'document.txt',mimeType:'text/plain',buffer:Buffer.alloc(1024*1024+123,65)});
  await expect(dialog.getByRole('link',{name:/document.txt/})).toBeVisible();
  await dialog.getByRole('button', { name: '追加', exact: true }).click();
  await expect(page.getByRole('cell', { name: `検証レコード ${key}` })).toBeVisible();
  const link=page.getByRole('link',{name:/document.txt/});
  const download=await page.request.get((await link.getAttribute('href'))!);
  expect((await download.body()).length).toBe(1024*1024+123);
  await page.getByRole('button', { name: 'レコードを編集' }).click();
  await page.getByRole('dialog').getByLabel('状態').fill('確認済み');
  await page.getByRole('dialog').getByRole('button', { name: '保存', exact: true }).click();
  await expect(page.getByRole('cell', { name: '確認済み' })).toBeVisible();

  const recent = await page.request.post('/api/v1/query', {
    headers: { Origin: new URL(page.url()).origin },
    data: {
      collection: `projects-${key}`,
      filters: [{ field: '$createdAt', op: 'dateRange', value: { preset: 'last7days', timezone: 'Asia/Tokyo' } }],
    },
  });
  expect(recent.ok()).toBe(true);
  expect((await recent.json()).records).toEqual([expect.objectContaining({
    data: expect.objectContaining({ title: `検証レコード ${key}` }),
  })]);

  await page.getByRole('button', { name: '横断検索' }).click();
  dialog = page.getByRole('dialog');
  await dialog.getByLabel('検索語').fill(`検証レコード ${key}`);
  await dialog.getByRole('button', { name: '検索', exact: true }).click();
  await dialog.getByRole('link', { name: new RegExp(`検証レコード ${key}`) }).click();
  await expect(page.getByRole('dialog').getByRole('heading', { name: 'レコードの詳細' })).toBeVisible();
  await expect(page.getByRole('dialog').getByText('確認済み', { exact: false })).toBeVisible();
  await expect(page.getByRole('dialog').getByRole('button')).toHaveCount(1);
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
  await expect(page.getByText('ダッシュボードを保存しました')).toBeVisible();
  await expect(page.getByRole('heading', { name: '記録を確認できました' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: '記録を確認できました' })).toBeVisible();

  // Exercise the actual JS evaluator and reactive controls against the disposable API.
  const board = 'controls-' + key;
  const saved = await page.request.put('/api/v1/pages/' + board, {
    headers: { Origin: new URL(page.url()).origin },
    data: {
      name: '入力と計算', slug: board,
      designer: { actions: { bump: { script: 'const n = widgets.qty ?? 0; hub.setWidget({name:"qty", value:n + 1});' } } },
      widgets: [
        { id:'qty', title:'個数', type:'number', x:0, y:0, w:4, h:3 },
        { id:'total', title:'合計', type:'formula', x:4, y:0, w:4, h:3, options:{expression:'(widgets.qty ?? 0) * 2'} },
        { id:'bump', title:'増やす', type:'button', x:8, y:0, w:4, h:3, options:{onClick:'bump'} },
      ],
    },
  });
  expect(saved.ok()).toBe(true);
  await page.goto('/#dashboards/' + board);
  await page.reload();
  await page.getByLabel('個数').fill('3');
  const total = page.locator('.widget-stat strong');
  await expect(total).toHaveText('6');
  await page.getByRole('button', { name:'増やす' }).click();
  await expect(total).toHaveText('8');

  await page.getByRole('navigation', { name: 'メインメニュー' }).getByRole('link', { name: 'テンプレート' }).click();
  await page.getByRole('button', { name: /OwnTracks 位置情報/ }).click();
  dialog = page.getByRole('dialog');
  const install = dialog.getByRole('button', { name: 'テンプレートを導入' });
  const installed = dialog.getByText('導入済み', { exact: true });
  await expect(install.or(installed)).toBeVisible();
  if (await install.isVisible()) {
    await install.click();
    await expect(page.getByRole('status')).toContainText('テンプレートを導入しました');
  } else {
    await dialog.getByRole('link', { name: 'ダッシュボードを開く' }).click();
  }
  await expect(page).toHaveURL(/#dashboards\/owntracks$/);
  await expect(page.getByRole('heading', { name: 'OwnTracks 位置情報', level: 1 })).toBeVisible();
  await expect(dialog).toBeHidden();
  await page.getByRole('navigation', { name: 'メインメニュー' }).getByRole('link', { name: 'テンプレート' }).click();
  await page.getByRole('button', { name: /OwnTracks 位置情報/ }).click();
  await expect(installed).toBeVisible();
  await expect(dialog.getByRole('link', { name: 'ダッシュボードを開く' })).toHaveAttribute('href', '#dashboards/owntracks');
  await dialog.getByRole('button', { name: '閉じる' }).click();

  await page.getByRole('link', { name: '設定', exact: true }).click();
  await expect(page.locator('.sidebar').getByText(`v${pkg.version}`, { exact: true })).toBeVisible();
  await page.getByRole('button', { name: '外観' }).click();
  const html = page.locator('html');
  const mode = page.getByLabel('カラーモード');
  await expect(mode).toHaveValue('system');
  await page.emulateMedia({ colorScheme: 'light' });
  await expect(html).toHaveAttribute('data-theme', 'light');
  const panel = page.locator('.settings-card');
  const lightBackground = await panel.evaluate((card) => getComputedStyle(card).backgroundColor);
  await mode.selectOption('dark');
  await expect(html).toHaveCSS('color-scheme', 'dark');
  await expect(panel).not.toHaveCSS('background-color', lightBackground);
  await page.reload();
  await expect(html).toHaveAttribute('data-theme', 'dark');
  await page.getByRole('button', { name: '外観' }).click();
  await expect(mode).toHaveValue('dark');
  await page.emulateMedia({ colorScheme: 'dark' });
  await mode.selectOption('light');
  await expect(html).toHaveAttribute('data-theme', 'light');
  await mode.selectOption('system');
  await expect(html).toHaveAttribute('data-theme', 'dark');
  await page.emulateMedia({ colorScheme: 'light' });
  await expect(html).toHaveAttribute('data-theme', 'light');

  await page.setViewportSize({ width: 320, height: 700 });
  await page.getByRole('button', { name: 'メニューを開く' }).click();
  const brand = page.getByRole('link', { name: /^Information Hub/ });
  await expect(brand).toBeInViewport();
  const fits = await brand.evaluate((link) => {
    const name = link.querySelector('.brand-name')!;
    const sidebar = link.closest('aside')!.getBoundingClientRect();
    const text = name.getBoundingClientRect();
    return text.left >= sidebar.left && text.right <= sidebar.right && name.scrollWidth <= name.clientWidth;
  });
  expect(fits).toBe(true);
});
