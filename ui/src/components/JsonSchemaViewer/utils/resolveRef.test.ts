import { describe, expect, it } from 'vitest';
import resolveRef from './resolveRef';

const base = '/schemas/test/v1/base.json#';
const other = '/schemas/test/v1/other.json#';
const common = '/schemas/test/common.json#';
const draft06 = 'http://json-schema.org/draft-06/schema#';
const references = {
  [base]: {
    definitions: { a: { type: 'string' }, 'b c%': { type: 'null' } },
  },
  [other]: { allOf: [{ type: 'boolean' }] },
  [common]: { type: 'object' },
  [draft06]: { title: 'draft-06' },
};

describe('resolveRef', () => {
  it.each([
    ['#', base, references[base]],
    ['#/definitions/a', base, { type: 'string' }],
    ['#/definitions/b c%25', base, { type: 'null' }],
    ['#/definitions/b%20c%25', base, { type: 'null' }],
    ['../common.json', common, { type: 'object' }],
    ['other.json#/allOf/0', other, { type: 'boolean' }],
    [common, common, { type: 'object' }],
    [draft06, draft06, { title: 'draft-06' }],
  ])('resolves %s', (ref, id, schema) => {
    expect(resolveRef(ref, base, references)).toEqual({ id, schema });
  });

  it('resolves against a base that is a URL', () => {
    expect(resolveRef('#/title', draft06, references)).toEqual({
      id: draft06,
      schema: 'draft-06',
    });
  });

  it('throws when the document does not exist', () => {
    expect(() => resolveRef('missing.json#', base, references)).toThrow(
      'Cannot find reference to `/schemas/test/v1/missing.json#`.'
    );
  });

  it('throws when the pointer does not exist', () => {
    for (const ref of ['#/definitions/b', '#/definitions/a/type/length']) {
      expect(() => resolveRef(ref, base, references)).toThrow(
        `Cannot find \`${ref.slice(1)}\` in \`${base}\`.`
      );
    }
  });
});
