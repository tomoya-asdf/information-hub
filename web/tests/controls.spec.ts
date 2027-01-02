import { expect, test } from '@playwright/test';

test('dashboard selections filter before aggregation and BMI uses the latest height', async ({ page }) => {
  const widgets = [
    { id: 'day', type: 'date', title: '対象日' },
    { id: 'meal', type: 'stat', title: '熱量', query: { collection: 'meals', metrics: [{ op: 'sum', field: 'kcal', as: 'total' }] }, options: { filterWidget: 'day', filterField: 'day', value: 'total', unit: 'kcal' } },
    { id: 'combo', type: 'combo', title: '単一', collection: 'choices', options: { value: 'code', label: 'name' } },
    { id: 'one', type: 'stat', title: '単一集計', savedQuery: 'filtered', options: { filterWidget: 'combo', filterField: 'code' } },
    { id: 'list', type: 'list', title: '複数', collection: 'choices', options: { value: 'code', label: 'name' } },
    { id: 'many', type: 'stat', title: '複数集計', collection: 'many', options: { filterWidget: 'list', filterField: 'code' } },
    { id: 'kg', type: 'stat', title: '体重', collection: 'weight', options: { value: 'kg', unit: 'kg', lookup: 'profile', expression:'lookup.height > 0 ? "BMI " + (row.kg / (lookup.height / 100) ** 2).toFixed(1) : "BMI —"' } },
  ].map((w, i) => ({ ...w, x: i % 2 * 6, y: Math.floor(i / 2) * 3, w: 6, h: 3 }));
  const routes: Record<string, unknown> = {
    setup: { configured: true }, me: { role: 'viewer', email: 'test@example.com' }, collections: [],
    pages: [{ slug: 'board', name: 'Board', widgets }], queries: [{ slug: 'filtered', name: 'Filtered', query: { collection: 'one', filters: [{ field: 'active', op: 'eq', value: true }] } }],
  };
  const requests = new Map();
  await page.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname.split('/').pop()!;
    if (path === 'events') return route.fulfill({ status: 204 });
    if (path === 'evaluate') {
      const {context}=route.request().postDataJSON();
      return route.fulfill({ json:{values:{expression:context.row?.kg && context.lookup?.height ? 'BMI 22.2':'BMI —'}} });
    }
    if (path !== 'query') return route.fulfill({ json: routes[path] });
    const q = route.request().postDataJSON();
    requests.set(q.collection, q);
    const data: Record<string, unknown[]> = { choices: [{ code: 1, name: 'A' }, { code: 2, name: 'B' }], profile: [{ height: 180 }], weight: [{ kg: 72 }] };
    const groups = q.metrics ? [{ total: q.filters[0].value === '2021-03-01' ? 500 : 700 }] : [];
    return route.fulfill({ json: { records: (data[q.collection] ?? []).map(data => ({ data })), groups, total: 0 } });
  });
  await page.goto('/#dashboards/board');
  await expect(page.getByText('BMI 22.2')).toBeVisible();
  const day = page.getByLabel('対象日');
  const today = await page.evaluate(() => new Date().toLocaleDateString('sv-SE'));
  await expect(day).toHaveValue(today);
  await expect(page.getByText('700')).toBeVisible();
  expect(requests.get('meals').filters[0]).toEqual({ field: 'day', op: 'eq', value: today });
  await day.fill('2021-03-01');
  await expect(page.getByText('500')).toBeVisible();
  await page.getByLabel('単一', { exact: true }).selectOption({ label: 'A' });
  await expect.poll(() => requests.get('one').filters).toEqual([{ field: 'active', op: 'eq', value: true }, { field: 'code', op: 'eq', value: 1 }]);
  await page.getByLabel('複数', { exact: true }).selectOption([{ label: 'A' }, { label: 'B' }]);
  await expect.poll(() => requests.get('many').filters).toEqual([{ field: 'code', op: 'in', value: [1, 2] }]);
});

test('drag handles save each resource list in the new order', async ({ page }) => {
  const items = ['first', 'second'].map(slug => ({ slug, name: slug, query: { collection: slug }, widgets: [], count: 0 }));
  const lists: Record<string, typeof items> = { collections: items, pages: items, queries: items };
  await page.route('**/api/v1/**', async route => {
    const key = new URL(route.request().url()).pathname.slice('/api/v1/'.length);
    if (key.startsWith('order/')) {
      const slugs = route.request().postDataJSON().slugs;
      lists[key.slice(6)] = slugs.map((slug: string) => items.find(item => item.slug === slug));
      return route.fulfill({ status: 204 });
    }
    if (key === 'events') return route.fulfill({ status: 204 });
    return route.fulfill({ json: key === 'setup' ? { configured: true } : key === 'me' ? { role: 'editor', email: 'test@example.com' } : lists[key] });
  });
  for (const section of ['collections', 'dashboards', 'queries']) {
    await page.goto('/#' + section);
    const handles = page.getByRole('button', { name: /の並び替え/ });
    await handles.first().dragTo(handles.last());
    await expect(handles.first()).toHaveAccessibleName('second の並び替え');
  }
});

test('admin can choose export sections and edit an existing token without issuing a new one', async ({ page }) => {
  const routes: Record<string, unknown> = {
    setup: { configured: true }, me: { email: 'test@example.com', role: 'admin' }, pages: [], queries: [], 'api-keys': [],
    collections: ['first', 'second'].map(slug => ({ slug, name: slug, count: 0 })),
    mcp: {
      settings: { enabled: true, maxItems: 50, disabledTools: [] }, log: [],
      tokens: [{ id: 'abc', label: 'existing', tools: ['lookup'], collections: ['first'] }],
      tools: [{ name: 'lookup', permission: 'read' }, { name: 'write', permission: 'update' }],
    },
  };
  await page.route('**/api/v1/**', async route => {
    const key = new URL(route.request().url()).pathname.slice('/api/v1/'.length);
    if (key === 'events' || key === 'mcp/tokens/abc') return route.fulfill({ status: 204 });
    return route.fulfill({ json: routes[key] });
  });
  await page.goto('/#settings');
  await page.getByRole('button', { name: 'Import / Export' }).click();
  await page.getByLabel('すべて選択').uncheck();
  await page.getByRole('checkbox', { name: 'クエリ' }).check();
  await expect(page.getByRole('checkbox', { name: 'レコードデータを含める' })).toBeDisabled();
  await expect(page.getByRole('link', { name: 'JSON をダウンロード' })).toHaveAttribute('href', '/api/v1/export?section=queries&data=false');
  await page.getByRole('button', { name: 'MCP Server', exact: true }).click();
  await page.getByRole('button', { name: '編集', exact: true }).click();
  await page.getByRole('checkbox', { name: /first/ }).uncheck();
  await page.getByRole('checkbox', { name: /second/ }).check();
  await page.getByText(/トークンに許可するツール/).click();
  await page.getByRole('checkbox', { name: /write/ }).check();
  page.once('dialog', dialog => dialog.accept());
  const request = page.waitForRequest('**/api/v1/mcp/tokens/abc');
  await page.getByRole('button', { name: '変更を保存' }).click();
  const update = await request;
  expect(update.method()).toBe('PUT');
  expect(update.postDataJSON()).toEqual({ label: 'existing', collections: ['second'], tools: ['lookup', 'write'] });
});
