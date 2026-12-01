import { describe, expect, it } from 'vitest';
import formatLastFireError from './formatLastFireError';

describe('formatLastFireError', () => {
  it('formats API errors', () => {
    const error = JSON.stringify({
      name: 'InsufficientScopes',
      message: 'Client message',
      statusCode: 403,
      body: { code: 'InsufficientScopes', message: 'Missing scopes' },
    });

    expect(formatLastFireError(error)).toBe(
      'API Error: InsufficientScopes\n\nMissing scopes'
    );
  });

  it('uses the error message without a body', () => {
    const error = JSON.stringify({ name: 'Error', message: 'oh noes' });

    expect(formatLastFireError(error)).toBe('oh noes');
  });

  it('returns other strings as is', () => {
    expect(formatLastFireError('Error: oopsie')).toBe('Error: oopsie');
    expect(formatLastFireError('null')).toBe('null');
    expect(formatLastFireError('{}')).toBe('{}');
  });
});
