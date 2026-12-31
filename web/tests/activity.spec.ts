import {test, expect} from '@playwright/test';
import {summary, shiftMonth} from '../src/lib/activity';

test('未記録と未来日は実施に含めない', () => {
  const s = summary(new Map([['2027-01-05', 4]]), '2027-01-04', '2027-01');
  expect(s).toMatchObject({elapsed:null, streak:0, active:0, total:0, rate:0});
});

test('年をまたぐ連続日数と当月の実施率', () => {
  expect(shiftMonth('2027-01', -1)).toBe('2026-12');
  const m = new Map([['2026-12-31',5],['2027-01-01',2]]);
  expect(summary(m,'2027-01-02','2027-01')).toMatchObject({
    elapsed:1, streak:2, active:1, total:2, prior:5, rate:50
  });
  expect(summary(m,'2027-01-03','2027-01').streak).toBe(0);
});

test('うるう年の過去月と当日の経過日数', () => {
  const s = summary(new Map([['2024-02-29',4],['2024-03-01',1]]),'2024-03-01','2024-02');
  expect(s).toMatchObject({denominator:29, total:4, elapsed:0, streak:2, offset:4});
  expect(s.cells).toHaveLength(29);
});
