import { describe, expect, it } from 'vitest';
import findRefDoc from './findRefDoc';

describe('findRefDoc', () => {
  it('finds a versioned reference', () => {
    const { filename, ref } = findRefDoc({
      type: 'api',
      serviceName: 'queue',
      apiVersion: 'v1',
    });

    expect(filename).toBe('references/queue/v1/api.json');
    expect(ref.serviceName).toBe('queue');
    expect(ref.apiVersion).toBe('v1');
  });

  it('finds a reference without specifying a version', () => {
    const { filename, ref } = findRefDoc({
      type: 'logs',
      serviceName: 'built-in-workers',
    });

    expect(filename).toBe('references/built-in-workers/v1/logs.json');
    expect(ref.serviceName).toBe('built-in-workers');
  });

  it('throws on an unknown type', () => {
    expect(() => findRefDoc({ type: 'nope', serviceName: 'queue' })).toThrow(
      'No version 0 schema for reference type nope'
    );
  });

  it('throws on an unknown service', () => {
    expect(() =>
      findRefDoc({ type: 'api', serviceName: 'nope', apiVersion: 'v1' })
    ).toThrow('No reference document found of type api for service nope v1');
  });
});
