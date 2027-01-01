import { expect, test, type Page } from '@playwright/test';

const collection = {
  slug: 'table-test', name: 'テーブル検証', version: 1, count: 30,
  schema: { properties: { title: { title: 'タイトル' }, description: { title: '説明' }, category: { title: '分類' }, reference: { title: '参照番号' } } },
};
const records = Array.from({ length: collection.count }, (_, index) => ({
  id: `record-${index}`, collection: collection.slug, updatedAt: '2026-01-01T00:00:00Z',
  data: {
    title: `検証レコード ${String(index).padStart(2, '0')}`, description: `一覧に表示する説明 ${index}`,
    category: '記録の分類', reference: '2026-1234567890', notes: `詳細のみのメモ ${index}`,
  },
}));
const result = { records, groups: [], total: records.length };

async function mockTables(page: Page, role: 'viewer' | 'editor' = 'viewer') {
  const routes: Record<string, unknown> = {
    setup: { configured: true }, me: { email: 'test@example.com', role },
    collections: [collection], query: result,
    pages: [{ slug: 'table-board', name: 'テーブルボード', widgets: [{
      id: 'records', type: 'table', title: '記録', x: 0, y: 0, w: 12, h: 5, collection: collection.slug, options: { columns: ['title'] },
    }] }],
    queries: [{ slug: 'table-query', name: 'テーブルクエリ', query: { collection: collection.slug } }],
    'queries/table-query/run': result,
  };
  await page.route('**/api/v1/**', async (route) => {
    const key = new URL(route.request().url()).pathname.slice('/api/v1/'.length);
    if (key === 'events') await route.fulfill({ status: 204 });
    else if (Object.hasOwn(routes, key)) await route.fulfill({ json: routes[key] });
    else await route.fulfill({ status: 404 });
  });
}

async function openCollection(page: Page, role?: 'editor') {
  await mockTables(page, role);
  await page.goto(`/#collections/${collection.slug}`, { waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('table')).toBeVisible();
}

function scrollPosition(page: Page) {
  return page.locator('.table-scroll').evaluate((table) => ({ x: table.scrollLeft, y: window.scrollY }));
}

test('dragging does not sort, and a row double-click opens read-only details and preserves scroll', async ({ page }) => {
  await openCollection(page, 'editor');
  const header = page.getByRole('columnheader', { name: /タイトル/ });
  const handle = page.getByRole('button', { name: 'タイトルの列幅を調整' });
  const initialWidth = (await header.boundingBox())!.width;
  const box = (await handle.boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2 + 90, box.y + box.height / 2, { steps: 5 });
  await page.mouse.up();
  const resizedWidth = (await header.boundingBox())!.width;
  expect(resizedWidth).toBeCloseTo(initialWidth + 90, 0);
  await expect(header).toHaveAttribute('aria-sort', 'none');
  await header.getByRole('button', { name: 'タイトル', exact: true }).click();
  await expect(header).toHaveAttribute('aria-sort', 'ascending');
  expect((await header.boundingBox())!.width).toBeCloseTo(resizedWidth, 0);

  const row = page.getByRole('row', { name: /検証レコード 22/ });
  const actionsCell = row.getByRole('cell').filter({ has: page.getByRole('checkbox') });
  await actionsCell.scrollIntoViewIfNeeded();
  const before = await scrollPosition(page);
  expect(before.y).toBeGreaterThan(0);
  await actionsCell.dblclick({ position: { x: 4, y: 4 } });
  const dialog = page.getByRole('dialog', { name: 'レコードの詳細' });
  await expect(dialog).toContainText('詳細のみのメモ 22');
  await expect(dialog.getByRole('button')).toHaveCount(1);
  await expect(dialog.getByRole('button', { name: '閉じる' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(row.getByRole('button', { name: '詳細' })).toBeFocused();
  expect(await scrollPosition(page)).toEqual(before);

  const checkbox = row.getByRole('checkbox');
  await checkbox.dblclick();
  await expect(checkbox).not.toBeChecked();
  await expect(dialog).toBeHidden();
});

test('dashboard widgets and saved queries use the same record details', async ({ page }) => {
  await mockTables(page);
  await page.goto('/#dashboards/table-board', { waitUntil: 'domcontentloaded' });
  const firstRow = page.getByRole('row', { name: /検証レコード 00/ });
  const dialog = page.getByRole('dialog', { name: 'レコードの詳細' });
  await firstRow.getByRole('button', { name: '詳細' }).click();
  await expect(dialog).toContainText('詳細のみのメモ 0');
  await dialog.getByRole('button', { name: '閉じる' }).click();

  await page.getByRole('link', { name: '保存済みクエリ', exact: true }).click();
  await page.getByRole('button', { name: '実行' }).click();
  await firstRow.getByRole('button', { name: '詳細' }).click();
  await expect(dialog).toContainText('詳細のみのメモ 0');
  await expect(dialog).toContainText('record-0');
});

test.describe('mobile', () => {
  test.use({ viewport: { width: 390, height: 720 }, isMobile: true, hasTouch: true });

  test('the row-end detail button stays reachable and closing preserves horizontal and vertical scroll', async ({ page }) => {
    await openCollection(page);
    await expect(page.getByRole('button', { name: '詳細', exact: true }).first()).toBeInViewport();
    const button = page.getByRole('row', { name: /検証レコード 22/ }).getByRole('button', { name: '詳細' });
    await button.scrollIntoViewIfNeeded();
    await page.locator('.table-scroll').evaluate((table) => { table.scrollLeft = 70; });
    const before = await scrollPosition(page);
    expect(before.x).toBeGreaterThan(0);
    expect(before.y).toBeGreaterThan(0);

    await button.tap();
    const dialog = page.getByRole('dialog', { name: 'レコードの詳細' });
    await expect(dialog).toContainText('詳細のみのメモ 22');
    await dialog.getByRole('button', { name: '閉じる' }).tap();
    await expect(dialog).toBeHidden();
    expect(await scrollPosition(page)).toEqual(before);
  });
});

test('leftmost actions can copy data into a new record', async ({ page }) => {
  await openCollection(page, 'editor');
  await expect(page.getByRole('columnheader').first()).toHaveText('操作');
  await page.getByRole('button', { name: 'レコードをコピー' }).first().click();
  const dialog = page.getByRole('dialog', { name: 'レコードをコピー' });
  await dialog.getByRole('button', { name: 'JSON 表示' }).click();
  expect(JSON.parse(await dialog.locator('textarea').inputValue())).toEqual(records[0].data);
  await expect(dialog.getByRole('button', { name: '追加' })).toBeVisible();
});
