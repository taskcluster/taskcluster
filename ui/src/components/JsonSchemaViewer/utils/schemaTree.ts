import type { JsonSchema } from '../types';
import { COMBINATION_TYPES, ERROR_TYPE, REF_TYPE } from './constants';
import resolveRef from './resolveRef';

export interface SchemaNode {
  schema: JsonSchema;
  type?: string | string[];
  name?: string;
  required?: boolean;
  contains?: boolean;
  /** `$id` of the document the schema is in, to resolve `$ref`s. */
  baseId: string;
  /**
   * The path from root to node, array of child indexes in
   * sequential order (for $refs and indentation level)
   * ex. [1, 0] = node at root.children[1].children[0]
   *              also has depth of 2 for indent size.
   */
  path: number[];
  children: TreeNode[];
}

export interface RefNode {
  /** the default node version when a $ref is shrunk */
  defaultNode: SchemaNode;
  /** the expanded node version when a $ref is expanded */
  expandedNode: TreeNode | null;
  /** whether the node is expanded or not */
  isExpanded: boolean;
}

export type TreeNode = SchemaNode | RefNode;

type NodeContext = Partial<
  Pick<SchemaNode, 'baseId' | 'name' | 'required' | 'contains'>
>;

export function isRefNode(node: TreeNode): node is RefNode {
  return 'isExpanded' in node;
}

function schemaType(schema: JsonSchema): SchemaNode['type'] {
  if ('type' in schema) {
    return schema.type as SchemaNode['type'];
  }

  /**
   * If type is specified via a keyword for combination or $ref,
   * define the type according to that keyword.
   * (if the type is not specified purposely for other reasons,
   *  leave as undefined instead)
   */
  return [...COMBINATION_TYPES, REF_TYPE].findLast(type => type in schema);
}

/**
 * Generate a tree that illustrates the recursive structure of a schema.
 *
 * @param schema
 * @param path path to current node/subtree (ex. [1, 0])
 */
export function createSchemaTree(
  schema: JsonSchema,
  path: number[] = [],
  context: NodeContext = {}
): TreeNode {
  const node: SchemaNode = {
    ...context,
    schema,
    type: schemaType(schema),
    baseId: schema.$id ?? context.baseId ?? '',
    path,
    children: [],
  };

  // If schema is a $ref type, create a ref node object instead.
  if ('$ref' in schema) {
    return { defaultNode: node, expandedNode: null, isExpanded: false };
  }

  const addChild = (subschema: JsonSchema, extra: NodeContext = {}) => {
    node.children.push(
      createSchemaTree(subschema, [...path, node.children.length], {
        baseId: node.baseId,
        ...extra,
      })
    );
  };

  if (typeof node.type === 'string' && COMBINATION_TYPES.includes(node.type)) {
    const options = schema[node.type];

    for (const option of Array.isArray(options) ? options : [options]) {
      addChild(option);
    }
  } else if (node.type === 'array') {
    const { items, contains } = schema;

    if (items !== undefined) {
      for (const item of Array.isArray(items) ? items : [items]) {
        addChild(item);
      }
    }

    if (contains !== undefined) {
      addChild(contains as JsonSchema, { contains: true });
    }
  } else if (node.type === 'object' && schema.properties) {
    const required = new Set(schema.required as string[] | undefined);

    for (const [name, property] of Object.entries(schema.properties)) {
      addChild(property, { name, required: required.has(name) });
    }
  }

  return node;
}

/**
 * Update the ref node at `path`, copying the nodes leading to it so that
 * the original schemaTree is left untouched.
 */
function updateRefNode(
  node: TreeNode | null,
  path: number[],
  update: (refNode: RefNode) => RefNode
): TreeNode {
  if (!node) {
    throw new Error('Cannot find the $ref node to update.');
  }

  if (path.length === 0) {
    return update(node as RefNode);
  }

  if (isRefNode(node)) {
    return {
      ...node,
      expandedNode: updateRefNode(node.expandedNode, path, update),
    };
  }

  const [childIndex, ...rest] = path;

  return {
    ...node,
    children: node.children.with(
      childIndex,
      updateRefNode(node.children[childIndex], rest, update)
    ),
  };
}

/**
 * Update the refNode's state to collapsed form.
 * (creates a new schemaTree object to maintain immutability
 *  of the original schemaTree state)
 */
export function shrinkRefNode(
  schemaTree: TreeNode,
  refDefaultNode: SchemaNode
) {
  return updateRefNode(schemaTree, refDefaultNode.path, refNode => ({
    ...refNode,
    isExpanded: false,
  }));
}

/**
 * Update the refNode's state to expanded form.
 * (creates a new schemaTree object to maintain immutability
 *  of the original schemaTree state)
 */
export function expandRefNode(
  schemaTree: TreeNode,
  refDefaultNode: SchemaNode,
  references: Record<string, unknown>
) {
  return updateRefNode(schemaTree, refDefaultNode.path, refNode => {
    /**
     * If ref tree node has never referenced the $ref schema before,
     * fetch the schema and store in expandedNode field in order to
     * cache the referenced schema within the ref node.
     */
    if (refNode.expandedNode) {
      return { ...refNode, isExpanded: true };
    }

    const { baseId, name, required, contains, path } = refDefaultNode;
    let referencedSchema: JsonSchema;
    let referencedBaseId = baseId;

    try {
      const { id, schema } = resolveRef(
        refDefaultNode.schema.$ref as string,
        baseId,
        references
      );

      referencedSchema = schema as JsonSchema;
      referencedBaseId = id;
    } catch (error) {
      referencedSchema = {
        type: ERROR_TYPE,
        description: (error as Error).message,
      };
    }

    return {
      ...refNode,
      isExpanded: true,
      expandedNode: createSchemaTree(referencedSchema, path, {
        baseId: referencedBaseId,
        name,
        required,
        contains,
      }),
    };
  });
}
