import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../../../utils/renderWithTheme';
import type { JsonSchema } from '../../types';
import SchemaViewer from '.';

function renderSchema(schema: JsonSchema, references: JsonSchema[] = []) {
  const root = { $id: '/schemas/test/root.json#', ...schema };

  renderWithTheme(
    <SchemaViewer schema={root} references={[root, ...references]} />
  );
}

function rows() {
  return screen.getAllByRole('rowheader').map(cell => cell.textContent);
}

function toggle(name: string) {
  fireEvent.click(
    screen.getByRole('button', { name: new RegExp(`^${name}:`) })
  );
}

describe('SchemaViewer', () => {
  it('toggles between the table and the source', () => {
    renderSchema({ title: 'Title', type: 'string' });

    fireEvent.click(screen.getByRole('button', { name: 'show source' }));
    expect(screen.queryByRole('table')).toBeNull();
    expect(document.querySelector('pre')?.textContent).toContain(
      '"title": "Title"'
    );

    fireEvent.click(screen.getByRole('button', { name: 'hide source' }));
    expect(rows()).toEqual(['string']);
  });

  it('renders object properties', () => {
    renderSchema({
      type: 'object',
      required: ['a'],
      properties: { a: { type: 'string' }, b: { type: ['integer', 'null'] } },
    });

    expect(rows()).toEqual(['{', 'a:string*', 'b:integer,null', '}']);
  });

  it('renders array items', () => {
    renderSchema({
      type: 'array',
      items: [{ type: 'integer' }, { type: 'string' }],
      contains: { type: 'null' },
    });

    expect(rows()).toEqual(['[', 'integer', 'string', 'null⊃', ']']);
  });

  it.each([
    ['oneOf', ['// One of', 'string', '// or', 'number']],
    ['anyOf', ['// Any of', 'string', '// or', 'number']],
    ['allOf', ['// All of', 'string', '// and', 'number']],
  ])('renders %s options', (keyword, expected) => {
    renderSchema({ [keyword]: [{ type: 'string' }, { type: 'number' }] });

    expect(rows()).toEqual(expected);
  });

  it('renders not', () => {
    renderSchema({ not: { type: 'null' } });

    expect(rows()).toEqual(['// Not', 'null']);
  });

  it('renders combinations next to a type', () => {
    renderSchema({
      type: 'string',
      anyOf: [{ format: 'uri' }, { format: 'regex' }],
    });

    expect(rows()).toEqual([
      'string',
      '// Any of',
      'string',
      '// or',
      'string',
    ]);
  });

  it('renders combinations next to object properties', () => {
    renderSchema({
      type: 'object',
      properties: { a: { type: 'string' } },
      oneOf: [{ properties: { b: { type: 'number' } } }],
    });

    expect(rows()).toEqual([
      '{',
      'a:string',
      '// One of',
      '{',
      'b:number',
      '}',
      '}',
    ]);
  });

  it('describes combinations of required properties next to a type', () => {
    renderSchema({
      type: 'object',
      properties: { a: { type: 'string' }, b: { type: 'string' } },
      oneOf: [{ required: ['a'] }, { required: ['b'] }],
    });

    expect(rows()).toEqual(['{', 'a:string', 'b:string', '}']);
    expect(screen.getByText('requires exactly one of: a, b')).toBeTruthy();
  });

  it('expands and collapses $refs', () => {
    renderSchema(
      {
        type: 'object',
        properties: {
          local: { $ref: '#/definitions/local' },
          remote: { $ref: 'other.json#/definitions/thing' },
        },
        definitions: { local: { type: 'number' } },
      },
      [
        {
          $id: '/schemas/test/other.json#',
          definitions: {
            thing: { type: 'object', properties: { a: { type: 'boolean' } } },
          },
        },
      ]
    );

    toggle('local');
    toggle('remote');
    expect(rows()).toEqual([
      '{',
      'local:number',
      'remote:{',
      'a:boolean',
      '}',
      '}',
    ]);

    toggle('local');
    toggle('remote');
    expect(rows()).toEqual(['{', 'local:$ref', 'remote:$ref', '}']);
  });

  it('expands $refs to $refs', () => {
    renderSchema({
      type: 'object',
      properties: { a: { $ref: '#/definitions/b' } },
      definitions: { b: { $ref: '#/definitions/c' }, c: { type: 'string' } },
    });

    toggle('a');
    expect(rows()).toEqual(['{', 'a:string', '}']);

    toggle('a');
    expect(rows()).toEqual(['{', 'a:$ref', '}']);
  });

  it('shows an error row for circular $refs', () => {
    renderSchema({
      type: 'object',
      properties: { a: { $ref: '#/definitions/b' } },
      definitions: {
        b: { $ref: '#/definitions/c' },
        c: { $ref: '#/definitions/b' },
      },
    });

    toggle('a');
    expect(rows()).toEqual(['{', 'a:error', '}']);
    expect(screen.getByText(/Circular/).textContent).toBe(
      'Circular $ref to #/definitions/b.'
    );
  });

  it('shows an error row for $refs that cannot be resolved', () => {
    renderSchema({
      type: 'object',
      properties: { missing: { $ref: 'missing.json#' } },
    });

    toggle('missing');

    expect(rows()).toEqual(['{', 'missing:error', '}']);
    expect(screen.getByText('/schemas/test/missing.json#').tagName).toBe(
      'CODE'
    );
  });

  it('keeps where each $ref is used when expanding the same schema', () => {
    renderSchema({
      type: 'object',
      required: ['a'],
      properties: {
        a: { $ref: '#/definitions/x' },
        b: { $ref: '#/definitions/x' },
      },
      definitions: { x: { type: 'string' } },
    });

    toggle('a');
    toggle('b');

    expect(rows()).toEqual(['{', 'a:string*', 'b:string', '}']);
  });

  it('does not render an untyped $ref target as a $ref', () => {
    renderSchema({
      type: 'object',
      properties: { a: { $ref: '#/definitions/x' } },
      definitions: { x: { description: 'untyped' } },
    });

    toggle('a');

    expect(rows()).toEqual(['{', 'a:', '}']);
  });

  it('keeps the annotations next to $refs when expanding them', () => {
    renderSchema({
      type: 'object',
      properties: {
        a: { $ref: '#/definitions/b', description: 'Where a is used' },
      },
      definitions: {
        b: { $ref: '#/definitions/c', title: 'B', default: 'x', minimum: 1 },
        c: { type: 'string', title: 'C', description: 'What c is' },
      },
    });

    toggle('a');

    const cell = screen.getAllByRole('cell')[1];

    expect(screen.getByText('B')).toBeTruthy();
    expect(screen.getByText('Where a is used')).toBeTruthy();
    expect(screen.queryByText('C')).toBeNull();
    expect(screen.queryByText('What c is')).toBeNull();
    expect(
      [...cell.querySelectorAll('.MuiChip-label')].map(c => c.textContent)
    ).toEqual(['default: x']);
  });

  it('resolves $refs in a referenced schema against its own document', () => {
    renderSchema(
      {
        type: 'object',
        properties: { a: { $ref: 'other.json#/definitions/a' } },
      },
      [
        {
          $id: '/schemas/test/other.json#',
          definitions: {
            a: {
              type: 'object',
              properties: { b: { $ref: '#/definitions/b' } },
            },
            b: { type: 'string' },
          },
        },
      ]
    );

    toggle('a');
    toggle('b');

    expect(rows()).toEqual(['{', 'a:{', 'b:string', '}', '}']);
  });

  it('collapses $refs when the schema changes', () => {
    const schemaWithX = (id: string, x: JsonSchema) => ({
      $id: id,
      type: 'object',
      properties: { a: { $ref: '#/definitions/x' } },
      definitions: { x },
    });
    const first = schemaWithX('/schemas/test/first.json#', { type: 'string' });
    const second = schemaWithX('/schemas/test/second.json#', {
      type: 'number',
    });
    const { rerender } = renderWithTheme(
      <SchemaViewer schema={first} references={[first]} />
    );

    toggle('a');
    rerender(<SchemaViewer schema={second} references={[second]} />);

    expect(rows()).toEqual(['{', 'a:$ref', '}']);
  });
});
