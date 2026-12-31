import { api, type QueryResult } from './api';

export function localDay(now = new Date()) {
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
}

// UTC is used only for arithmetic on calendar dates, including DST transitions.
const dayMs = 86400000;
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);
export function shiftMonth(month: string, by: number) {
  const d = new Date(month + '-01T00:00:00Z');
  d.setUTCMonth(d.getUTCMonth() + by);
  return iso(d.getTime()).slice(0, 7);
}

export function summary(days: Map<string, number>, today: string, month: string) {
  const start = Date.parse(month + '-01');
  const end = Date.parse(shiftMonth(month, 1) + '-01');
  const previous = shiftMonth(month, -1);
  let last = '', total = 0, prior = 0, active = 0;
  for (const [day, n] of days) {
    if (day > today || n <= 0) continue;
    if (day > last) last = day;
    if (day.startsWith(month + '-')) { total += n; active++; }
    if (day.startsWith(previous + '-')) prior += n;
  }
  const elapsed = last ? (Date.parse(today) - Date.parse(last)) / dayMs : null;
  let streak = 0;
  // An unfinished day does not break yesterday's streak.
  if (elapsed === 0 || elapsed === 1) {
    for (let t = Date.parse(last); (days.get(iso(t)) ?? 0) > 0; t -= dayMs) streak++;
  }
  const cells = Array.from({length: (end - start) / dayMs}, (_, i) => {
    const date = iso(start + i * dayMs);
    return {date, n: date > today ? 0 : days.get(date) ?? 0};
  });
  const denominator = month === today.slice(0,7) ? Number(today.slice(-2)) : cells.length;
  return {last, elapsed, streak, total, prior, active, denominator, cells,
    rate: Math.round(1000 * active / denominator) / 10, offset: new Date(start).getUTCDay()};
}

export async function totals(collection: string, date: string, field: string, today: string,
                             counter: boolean, cancelled: () => boolean) {
  const result = new Map<string, number>();
  const limit = 500;
  for (let offset = 0; !cancelled(); offset += limit) {
    const {groups} = await api<QueryResult>('/query', 'POST', {
      collection, filters: [{field: date, op: counter ? 'eq' : 'lte', value: today}],
      sort: [{field: date, desc: true}], groupBy: [date],
      metrics: [{op: 'sum', field, as: 'activityTotal'}], offset, limit
    });
    for (const row of groups) {
      const key = String(row[date]), n = Number(row.activityTotal);
      if (!/^\d{4}-\d{2}-\d{2}$/.test(key) || !Number.isSafeInteger(n) || n < 1)
        throw new Error('日付と正の整数の回数が必要です。項目設定を確認してください。');
      result.set(key, n);
    }
    if (groups.length < limit) break;
  }
  return result;
}

export async function adjust(collection: string, date: string, field: string, day: string, delta: 1 | -1) {
  const base = '/collections/' + collection;
  if (delta === 1) {
    await api(base + '/records', 'POST', {data: {[date]: day, [field]: 1}});
    return;
  }
  const {records} = await api<QueryResult>('/query', 'POST', {
    collection, filters: [{field: date, op: 'eq', value: day}],
    sort: [{field: '$createdAt', desc: true}], limit: 1
  });
  const record = records[0];
  if (!record) throw new Error('対象の記録がありません。');
  const {data, id, revision} = record;
  const n = data[field];
  if (data[date] !== day || typeof n !== 'number' || !Number.isSafeInteger(n) || n < 1 || !revision)
    throw new Error('対象の記録を確認してください。');
  if (n === 1) {
    const details = Object.entries(data).filter(([k]) => k !== date && k !== field)
      .map(([k,v]) => k + '：' + String(v)).join('\n');
    if (!confirm(day + ' の最新の1回をレコードごと削除しますか？\n' + details)) return;
  }
  if (localDay() !== day) throw new Error('日付が変わりました。回数を確認してください。');
  const op = n === 1 ? {action:'delete', id, revision} :
    {action:'update', id, revision, data:{...data, [field]: n-1}};
  await api(base + '/batch', 'POST', {operations:[op]});
}
