import { ClientSecretCredential } from '@azure/identity';
import { ComputeManagementClient } from '@azure/arm-compute';
import { NetworkManagementClient } from '@azure/arm-network';
import { ResourceManagementClient, getContinuationToken as getResourcesContinuationToken } from '@azure/arm-resources';
import { DeploymentsClient } from '@azure/arm-resourcesdeployments';
import * as msRestJS from '@azure/ms-rest-js';
import { AzureServiceClient } from '@azure/ms-rest-azure-js';

const azureApi = {
  ClientSecretCredential,
  ComputeManagementClient,
  NetworkManagementClient,
  ResourceManagementClient,
  DeploymentsClient,
  // The resources SDK exposes page tokens through this helper.
  getResourcesContinuationToken,
  msRestJS,
  AzureServiceClient,
};

export default azureApi;
