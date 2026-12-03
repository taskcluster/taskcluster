import { describe, expect, it } from 'vitest';
import { createSchemaTree, expandRefNode } from './schemaTree';

interface Node {
  schema: Record<string, unknown>;
  children: RefNode[];
}

interface RefNode {
  defaultNode: Node;
  expandedNode: Node;
}

function expandRoot(
  root: { $id: string; $ref: string },
  references: Record<string, object> = { [root.$id]: root }
) {
  const tree = createSchemaTree(root);

  if (!('defaultNode' in tree)) {
    throw new Error('expected a $ref node');
  }

  return expandRefNode(tree, tree.defaultNode, references) as RefNode;
}

function expandDefinition(definition: object) {
  return expandRoot({
    $id: '/schemas/test/root.json#',
    $ref: '#/definitions/x',
    definitions: { x: definition },
  } as { $id: string; $ref: string });
}

describe('expandRefNode', () => {
  it('does not modify the referenced schema', () => {
    const definition = { type: 'string' };

    expandDefinition(definition);
    expect(definition).toEqual({ type: 'string' });
  });

  it('does not render an untyped target as a $ref', () => {
    const { expandedNode } = expandDefinition({ description: 'untyped' });
    expect(expandedNode.schema._type).toBeUndefined();
  });

  it('resolves $refs in a referenced schema against its own document', () => {
    const root = {
      $id: '/schemas/test/root.json#',
      $ref: 'other.json#/definitions/a',
    };
    const other = {
      $id: '/schemas/test/other.json#',
      definitions: {
        a: { type: 'object', properties: { x: { $ref: '#/definitions/b' } } },
        b: { type: 'string' },
      },
    };
    const references = { [root.$id]: root, [other.$id]: other };
    const tree = expandRoot(root, references);
    const { expandedNode } = expandRefNode(
      tree,
      tree.expandedNode.children[0].defaultNode,
      references
    ) as RefNode;

    expect(expandedNode.children[0].expandedNode.schema._type).toBe('string');
  });
});
