import { MonitorManager } from '@taskcluster/lib-monitor';

MonitorManager.registerMetric('authSuccessTotal', {
  name: 'auth_success_total',
  type: 'counter',
  title: 'Total number of successful authentication attempts',
  description: 'Total number of successful authentication attempts',
  labels: {
    clientId: 'Client ID that authenticated',
    scheme: 'Authentication scheme (hawk, bewit, none)',
  },
});

MonitorManager.registerMetric('authFailureTotal', {
  name: 'auth_failure_total',
  type: 'counter',
  title: 'Total number of failed authentication attempts',
  description: 'Total number of failed authentication attempts',
  labels: {
    reason: 'Failure reason category',
    scheme: 'Attempted authentication scheme',
  },
});

MonitorManager.registerMetric('authAdditionalTokenTotal', {
  name: 'auth_additional_token_total',
  type: 'counter',
  title: 'Total number of successful authentication attempts using an additional access token',
  description:
    'Total number of successful authentication attempts signed with one of the `additionalAccessTokens` of a static client',
  labels: {
    clientId: 'Static client ID whose additional access token was used',
    scheme: 'Authentication scheme (hawk, bewit)',
  },
});

MonitorManager.register({
  name: 'additionalTokenUsed',
  title: 'Additional Access Token Used',
  type: 'auth.additional-token-used',
  version: 1,
  level: 'info',
  description: 'A request was authenticated with one of the `additionalAccessTokens` of a static client.',
  fields: {
    staticClientId: 'The static client whose additional access token was used.',
    clientId: 'The clientId of the request, which differs from staticClientId for named temporary credentials.',
    scheme: 'Authentication scheme (hawk, bewit)',
  },
});
