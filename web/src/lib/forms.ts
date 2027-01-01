import { z } from 'zod';
import { slugSchema } from './validation';

export type Values = Record<string, unknown>;
const source = z.object({
  collection: slugSchema.optional(), field: z.string().min(1), label: z.string().optional(),
  copy: z.record(z.string(), z.string()).default({}), detail: z.array(z.string()).default([])
});
export type Source = z.infer<typeof source>;
export type Field = {
  title?: string; type?: string; format?: string; enum?: unknown[]; default?: unknown;
  'x-default'?: string; 'x-order'?: number; 'x-keep'?: boolean;
  'x-sources'?: Source[]; 'x-formula'?: string; 'x-validate'?: string;
  'x-calc'?: { op: 'add' | 'subtract' | 'multiply' | 'divide'; left: string; right: string; decimals?: number };
};
export type Fields = Record<string, Field>;
export function sources(field: Field) {
  return z.array(source).max(8).parse(field['x-sources'] ?? []);
}

export function initial(fields: Fields, previous?: Values) {
  const now = new Date();
  const day = new Date(now.getTime() - now.getTimezoneOffset()*60000).toISOString().slice(0,10);
  return Object.fromEntries(Object.entries(fields).map(([k, f]) => [
    k, f?.['x-keep'] && previous?.[k] !== undefined ? previous[k] :
      f?.['x-default'] === 'today' ? day : f?.['x-default'] === 'now' ? now.toISOString() : f?.default
  ]).filter(([, v]) => v !== undefined));
}

// Resolve dependencies independently of JSON property order. Never evaluate template code.
export function calculate(fields: Fields, input: Values): Values {
  const out = { ...input };
  const pending = new Set<string>(), done = new Set<string>();
  function resolve(key: string): unknown {
    if (!Object.hasOwn(fields,key)) throw new Error('計算元の項目がありません: ' + key);
    const rule = fields[key]?.['x-calc'];
    if (!rule || done.has(key)) return out[key];
    if (pending.has(key)) throw new Error('計算項目が循環しています: ' + key);
    pending.add(key);
    const a = resolve(rule.left), b = resolve(rule.right);
    delete out[key];
    if (typeof a === 'number' && typeof b === 'number') {
      let n: number;
      switch (rule.op) {
        case 'add': n = a + b; break;
        case 'subtract': n = a - b; break;
        case 'multiply': n = a * b; break;
        case 'divide': n = a / b; break;
        default: throw new Error('計算方法を確認してください: ' + key);
      }
      const precision = rule.decimals ?? 6;
      if (!Number.isFinite(n) || !Number.isInteger(precision) || precision < 0 || precision > 12)
        throw new Error('計算できません: ' + key);
      out[key] = Number(n.toFixed(precision));
    }
    pending.delete(key);
    done.add(key);
    return out[key];
  }
  for (const key of Object.keys(fields)) resolve(key);
  return out;
}

export function fill(fields: Fields, values: Values, key: string, source: Source, row: Values) {
  const result = { ...values, [key]: row[source.field] };
  for (const [target, origin] of Object.entries(source.copy)) {
    if (!Object.hasOwn(fields,target) || target === '__proto__' || target === key || fields[target]?.['x-calc'] || fields[target]?.['x-formula']) continue;
    if (Object.hasOwn(row,origin)) result[target] = row[origin];
    else delete result[target];
  }
  return result;
}
