import type { IAuthenticateGeneric, ICredentialTestRequest, ICredentialType, INodeProperties } from 'n8n-workflow';

export class InformationHubApi implements ICredentialType {
  name = 'informationHubApi';
  displayName = 'information-hub API';
  properties: INodeProperties[] = [
    { displayName: 'Base URL', name: 'baseUrl', type: 'string', default: 'http://gateway', required: true, placeholder: 'https://hub.example.com' },
    { displayName: 'API Key', name: 'apiKey', type: 'string', typeOptions: { password: true }, default: '', required: true },
  ];
  authenticate: IAuthenticateGeneric = { type: 'generic', properties: { headers: { Authorization: '=Bearer {{$credentials.apiKey}}' } } };
  test: ICredentialTestRequest = { request: { baseURL: '={{$credentials.baseUrl.replace(/\\/$/, "")}}', url: '/api/v1/me', method: 'GET' } };
}
