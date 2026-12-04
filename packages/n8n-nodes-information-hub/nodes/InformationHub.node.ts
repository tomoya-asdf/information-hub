import { NodeConnectionTypes, NodeOperationError, type IDataObject, type IExecuteFunctions, type INodeExecutionData, type INodeType, type INodeTypeDescription } from 'n8n-workflow';
import { collectionOptions, fieldOptions, object, request } from './client';

export class InformationHub implements INodeType {
  description: INodeTypeDescription = {
    displayName: 'information-hub', name: 'informationHub', group: ['transform'], version: 1,
    description: 'Create, update, query and aggregate records in information-hub',
    defaults: { name: 'information-hub' }, inputs: [NodeConnectionTypes.Main], outputs: [NodeConnectionTypes.Main],
    credentials: [{ name: 'informationHubApi', required: true }],
    properties: [
      { displayName: 'Operation', name: 'operation', type: 'options', noDataExpression: true, default: 'create', options: [
        { name: 'Aggregate', value: 'aggregate', action: 'Aggregate records' },
        { name: 'Batch', value: 'batch', action: 'Execute a batch of record operations' },
        { name: 'Create', value: 'create', action: 'Create a record' },
        { name: 'Delete', value: 'delete', action: 'Delete a record' },
        { name: 'Get', value: 'get', action: 'Get a record' },
        { name: 'List', value: 'list', action: 'List records' },
        { name: 'Search Across Collections', value: 'search', action: 'Search across collections' },
        { name: 'Update', value: 'update', action: 'Update a record' },
        { name: 'Upsert', value: 'upsert', action: 'Upsert a record' },
      ] },
      { displayName: 'Collection Name or ID', name: 'collection', type: 'options', typeOptions: { loadOptionsMethod: 'collectionOptions' }, default: '', required: true, displayOptions: { hide: { operation: ['search'] } } },
      { displayName: 'Record ID', name: 'recordId', type: 'string', default: '', required: true, displayOptions: { show: { operation: ['get', 'update', 'delete'] } } },
      { displayName: 'Data', name: 'data', type: 'json', default: '{}', required: true, displayOptions: { show: { operation: ['create', 'update', 'upsert'] } } },
      { displayName: 'Upsert by', name: 'matchBy', type: 'options', default: 'fields', options: [{ name: 'Unique Fields', value: 'fields' }, { name: 'Record ID', value: 'id' }], displayOptions: { show: { operation: ['upsert'] } } },
      { displayName: 'Upsert Record ID', name: 'upsertId', type: 'string', default: '', required: true, displayOptions: { show: { operation: ['upsert'], matchBy: ['id'] } } },
      { displayName: 'Unique Field Names or IDs', name: 'match', type: 'multiOptions', typeOptions: { loadOptionsMethod: 'fieldOptions', loadOptionsDependsOn: ['collection'] }, default: [], required: true, displayOptions: { show: { operation: ['upsert'], matchBy: ['fields'] } }, description: 'Choose the complete set of fields for a configured unique key' },
      { displayName: 'Search Text', name: 'text', type: 'string', default: '', required: true, displayOptions: { show: { operation: ['search'] } } },
      { displayName: 'Query Options', name: 'query', type: 'json', default: '{}', displayOptions: { show: { operation: ['list'] } }, description: 'Filters, sort, limit and offset' },
      { displayName: 'Aggregation', name: 'aggregation', type: 'json', default: '{"metrics":[{"op":"count","as":"count"}]}', displayOptions: { show: { operation: ['aggregate'] } }, description: 'Metrics, groupBy, filters and sort' },
      { displayName: 'Batch Operations', name: 'batch', type: 'json', default: '{"operations":[]}', displayOptions: { show: { operation: ['batch'] } } },
    ],
  };
  methods = { loadOptions: { collectionOptions, fieldOptions } };

  async execute(this: IExecuteFunctions): Promise<INodeExecutionData[][]> {
    const input = this.getInputData();
    const output: INodeExecutionData[] = [];
    for (let index = 0; index < input.length; index++) {
      try {
        const json = await executeItem(this, index);
        output.push({ json, pairedItem: { item: index } });
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        if (!this.continueOnFail()) throw new NodeOperationError(this.getNode(), message, { itemIndex: index });
        output.push({ json: { error: message }, pairedItem: { item: index } });
      }
    }
    return [output];
  }
}

async function executeItem(ctx: IExecuteFunctions, index: number): Promise<IDataObject> {
  const operation = ctx.getNodeParameter('operation', index) as string;
  if (operation === 'search') {
    const text = String(ctx.getNodeParameter('text', index));
    return request(ctx, `/search?${new URLSearchParams({ q: text })}`);
  }
  const collection = String(ctx.getNodeParameter('collection', index));
  const base = `/collections/${encodeURIComponent(collection)}`;
  const recordPath = () => `${base}/records/${encodeURIComponent(String(ctx.getNodeParameter('recordId', index)))}`;
  const data = () => object(ctx.getNodeParameter('data', index));

  switch (operation) {
    case 'create': return request(ctx, `${base}/records`, 'POST', { data: data() });
    case 'get': return request(ctx, recordPath());
    case 'update': return request(ctx, recordPath(), 'PUT', { data: data() });
    case 'delete': await request(ctx, recordPath(), 'DELETE'); return { deleted: true };
    case 'upsert': {
      const match = ctx.getNodeParameter('matchBy', index) === 'fields';
      const key = match ? { match: ctx.getNodeParameter('match', index) as string[] } : { id: String(ctx.getNodeParameter('upsertId', index)) };
      return request(ctx, `${base}/upsert`, 'POST', { data: data(), ...key });
    }
    case 'list': return request(ctx, '/query', 'POST', { ...object(ctx.getNodeParameter('query', index)), collection });
    case 'aggregate': return request(ctx, '/query', 'POST', { ...object(ctx.getNodeParameter('aggregation', index)), collection });
    case 'batch': return { records: await request<IDataObject[]>(ctx, `${base}/batch`, 'POST', object(ctx.getNodeParameter('batch', index))) };
    default: throw new Error(`Unsupported operation: ${operation}`);
  }
}
