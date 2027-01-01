import assert from 'node:assert';
import helper from './helper.js';
import testing from '@taskcluster/lib-testing';
import { setSetupRetryInterval } from '../src/providers/index.js';
import { AzureProvider } from '../src/providers/azure/index.js';

helper.secrets.mockSuite(testing.suiteName(), [], (mock, skipping) => {
  helper.withDb(mock, skipping);
  helper.withPulse(skipping);
  helper.withFakeNotify(skipping);
  helper.withProviders();
  helper.resetTables();

  suite('failing provider setup', () => {
    let monitor;
    setup(async () => {
      monitor = await helper.load('monitor');

      setSetupRetryInterval(100); // 100ms by default, to avoid providers retrying for too long

      // load cfg so that helper.load.cfg(..) works later
      await helper.load('cfg');

      // reset the 'providers' component after each test
      helper.load.remove('providers');
    });

    teardown(() => {
      // check for and flush the errors about the provider starting up
      assert(
        monitor.manager.messages.every(msg => msg.Type === 'monitor.error' && msg.Fields.message === 'setup failure')
      );
      monitor.manager.reset();
    });

    test('failed provider is not included in forAll, but has returns true', async () => {
      helper.load.cfg('providers.testing1.setupFailure', 1);
      const providers = await helper.load('providers');
      await providers.forAll(prov => assert.notEqual(prov.providerId, 'testing1'));
      assert(providers.has('testing1'));
    });

    test('failed provider is returned by get with `setupFailed` property', async () => {
      helper.load.cfg('providers.testing1.setupFailure', 1);
      const providers = await helper.load('providers');
      assert.deepEqual(providers.get('testing1'), { setupFailed: true });
    });

    test('failed provider is included in providerIdsOfType', async () => {
      helper.load.cfg('providers.testing1.setupFailure', 1);
      const providers = await helper.load('providers');
      assert(providers.get('testing1').setupFailed);
      assert.deepEqual(providers.providerIdsOfType('testing').slice(0, 2), ['testing1', 'testing2']);
      assert(providers.providerIdsOfType('testing').every(id => providers.has(id)));
      assert(!providers.providerIdsOfType('azure').includes('testing1'));
    });

    test('azureProviderIds includes azure providers whose setup failed', async () => {
      helper.load.cfg('providers.azure1', {
        providerType: 'azure',
        subscriptionId: 'x',
        tenantId: 'x',
        clientId: 'x',
        clientSecret: 'x',
        storageAccount: 'x',
        resourceGroup: 'x',
      });
      // fail azure1's first setup attempt only; later attempts (retries) succeed
      // so that no retry timer outlives this test
      const original = AzureProvider.prototype.setup;
      let failed = false;
      AzureProvider.prototype.setup = async function () {
        if (this.providerId === 'azure1' && !failed) {
          failed = true;
          throw new Error('setup failure');
        }
      };
      try {
        helper.load.remove('azureProviderIds');
        const providers = await helper.load('providers');
        assert(providers.get('azure1').setupFailed);
        const ids = await helper.load('azureProviderIds');
        assert(ids.split(',').includes('azure1'), `azure1 missing from azureProviderIds: "${ids}"`);
        // wait for the retry to succeed
        while (providers.get('azure1').setupFailed) {
          await testing.sleep(10);
        }
      } finally {
        AzureProvider.prototype.setup = original;
        helper.load.remove('azureProviderIds');
      }
    });

    test('provider is returned by get once it succeeds', async () => {
      setSetupRetryInterval(5); // very short, since we want this to recover quickly
      helper.load.cfg('providers.testing1.setupFailure', 2);
      const providers = await helper.load('providers');
      let loops = 0;
      while (loops < 100 && providers.get('testing1').setupFailed) {
        loops++;
        await testing.sleep(3);
      }
      assert(loops > 0);
      assert(!providers.get('testing1').setupFailed);
    });
  });
});
