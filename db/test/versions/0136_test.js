import testing from '@taskcluster/lib-testing';

suite(testing.suiteName(), () => {
  // The new update_hook_schedule_if_unchanged function is exercised in
  // db/test/fns/hooks_test.js.
  // No schema migration in this version — function addition only.
});
