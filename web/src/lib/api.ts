import type { components } from '../../../shared/api';

type Schemas = components['schemas'];
export type User = Schemas['User'];
export type Collection = Schemas['Collection'];
export type CollectionInput = Schemas['CollectionInput'];
export type RecordItem = Schemas['Record'];
export type Query = Schemas['Query'];
export type QueryResult = Schemas['QueryResult'];
export type SavedQuery = Schemas['SavedQuery'];
export type Page = Schemas['Page'];
export type Widget = Schemas['Widget'];
export type Template = Schemas['Template'];
export type HubEvent = Schemas['Event'];
export type Audit = Schemas['Audit'];
export type ApiKey = Schemas['ApiKey'];
export type Webhook = Schemas['Webhook'];
export type Delivery = Schemas['Delivery'];
export type Version = Schemas['Version'];
export type DeduplicationResult = Schemas['DeduplicationResult'];

export class ApiError extends Error {
  constructor(message: string, public status: number) { super(message); }
}

export async function api<T = void>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const response = await fetch(`/api/v1${path}`, {
    method,
    headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : body instanceof Blob ? body : JSON.stringify(body),
  });
  if (!response.ok) {
    const problem = await response.json().catch(() => null);
    throw new ApiError(problem?.error || `通信エラー (HTTP ${response.status})`, response.status);
  }
  return response.status === 204 ? undefined as T : response.json();
}

export function parseObject(raw: string): Record<string, unknown> {
  let value: unknown;
  try { value = JSON.parse(raw); } catch { throw new Error('JSON の書式を確認してください'); }
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error('JSON オブジェクトを入力してください');
  return value as Record<string, unknown>;
}

export const formatDate = (value: string) => new Intl.DateTimeFormat('ja-JP', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
export const pretty = (value: unknown) => JSON.stringify(value, null, 2);
export const display = (value: unknown) => value == null ? '—' : typeof value === 'string' ? value : JSON.stringify(value);
export const errorMessage = (error: unknown) => error instanceof Error ? error.message : String(error);
export type Notify = (text: string) => void;
