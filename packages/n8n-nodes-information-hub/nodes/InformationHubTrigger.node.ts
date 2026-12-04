import { NodeConnectionTypes, type INodeExecutionData, type INodeType, type INodeTypeDescription, type IPollFunctions } from 'n8n-workflow';
import { collectionOptions, request, type EventHistory } from './client';

export class InformationHubTrigger implements INodeType {
  description: INodeTypeDescription = {
    displayName: 'information-hub Trigger', name: 'informationHubTrigger', group: ['trigger'], version: 1,
    description: 'Start a workflow when a record changes', defaults: { name: 'information-hub Trigger' },
    inputs: [], outputs: [NodeConnectionTypes.Main], polling: true,
    credentials: [{ name: 'informationHubApi', required: true }],
    properties: [
      { displayName: 'Collection Names or IDs', name: 'collections', type: 'multiOptions', typeOptions: { loadOptionsMethod: 'collectionOptions' }, default: [], description: 'Leave blank to monitor every collection' },
      { displayName: 'Events', name: 'events', type: 'multiOptions', default: ['record.created', 'record.updated', 'record.deleted'], options: [
        { name: 'Created', value: 'record.created' }, { name: 'Deleted', value: 'record.deleted' }, { name: 'Updated', value: 'record.updated' },
      ] },
    ],
  };
  methods = { loadOptions: { collectionOptions } };

  async poll(this: IPollFunctions): Promise<INodeExecutionData[][] | null> {
    const state = this.getWorkflowStaticData('node');
    const history = await request<EventHistory>(this, `/events/history${typeof state.cursor === 'number' ? `?after=${state.cursor}` : ''}`);
    const collections = this.getNodeParameter('collections') as string[];
    const events = this.getNodeParameter('events') as string[];
    const items = history.events.filter((e) => (!collections.length || collections.includes(e.collection)) && events.includes(e.type));
    state.cursor = history.cursor;
    return items.length ? [items.map((item) => ({ json: { ...item } }))] : null;
  }
}
