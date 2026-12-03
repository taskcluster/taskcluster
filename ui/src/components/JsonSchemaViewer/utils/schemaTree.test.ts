import { describe, expect, it } from 'vitest';
import { createSchemaTree, expandRefNode } from './schemaTree';

function expand(definition: object) {
  const root = {
    $id: '/schemas/test/root.json#',
    $ref: '#/definitions/x',
    definitions: { x: definition },
  };
  const tree = createSchemaTree(root);

  if (!('defaultNode' in tree)) {
    throw new Error('expected a $ref node');
  }

  return expandRefNode(tree, tree.defaultNode, { [root.$id]: root }) as {
    expandedNode: { schema: Record<string, unknown> };
  };
}

describe('expandRefNode', () => {
  it('does not modify the referenced schema', () => {
    const definition = { type: 'string' };

    expand(definition);
    expect(definition).toEqual({ type: 'string' });
  });

  it('does not render an untyped target as a $ref', () => {
    const { expandedNode } = expand({ description: 'untyped' });
    expect(expandedNode.schema._type).toBeUndefined();
  });
});
