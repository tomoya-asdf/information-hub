import type { IDataObject, IExecuteFunctions, IHttpRequestMethods, ILoadOptionsFunctions, IPollFunctions } from 'n8n-workflow';
import type { components } from '../../../shared/api';

export type Collection = components['schemas']['Collection'];
export type EventHistory = components['schemas']['EventHistory'];
type Context = IExecuteFunctions | ILoadOptionsFunctions | IPollFunctions;

export async function request<T>(ctx: Context, path: string, method: IHttpRequestMethods = 'GET', body?: IDataObject): Promise<T> {
  const credentials = await ctx.getCredentials('informationHubApi');
  const base = String(credentials.baseUrl).replace(/\/+$/, '');
  return await ctx.helpers.httpRequestWithAuthentication.call(ctx, 'informationHubApi', {
    method, url: `${base}/api/v1${path}`, body, json: true, disableFollowRedirect: true, timeout: 15000,
  }) as T;
}

export async function collectionOptions(this: ILoadOptionsFunctions) {
  const items = await request<Collection[]>(this, '/collections');
  return items.map((item) => ({ name: item.name, value: item.slug, description: item.description }));
}

export async function fieldOptions(this: ILoadOptionsFunctions) {
  const slug = String(this.getCurrentNodeParameter('collection') ?? '');
  if (!slug) return [];
  const item = await request<Collection>(this, `/collections/${encodeURIComponent(slug)}`);
  const properties = (item.schema.properties ?? {}) as Record<string, { title?: string }>;
  return Object.entries(properties).map(([name, property]) => ({ name: property?.title ?? name, value: name, description: name }));
}

export function object(value: unknown): IDataObject {
  const parsed: unknown = typeof value === 'string' ? JSON.parse(value) : value;
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('Enter a JSON object.');
  return parsed as IDataObject;
}
