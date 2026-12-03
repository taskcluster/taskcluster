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
  children: SchemaNode[];
}

type NodeContext = Partial<
  Pick<SchemaNode, 'baseId' | 'name' | 'required' | 'contains'>
>;

export function isRef(node: SchemaNode) {
  return '$ref' in node.schema;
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
): SchemaNode {
  const node: SchemaNode = {
    ...context,
    schema,
    type: schemaType(schema),
    baseId: schema.$id ?? context.baseId ?? '',
    path,
    children: [],
  };

  if (isRef(node)) {
    return node;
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

export function expandRef(
  refNode: SchemaNode,
  references: Record<string, unknown>
): SchemaNode {
  const { name, required, contains, path } = refNode;
  let { schema, baseId } = refNode;
  const seen = new Set<unknown>();

  try {
    while ('$ref' in schema) {
      const resolved = resolveRef(schema.$ref as string, baseId, references);

      if (seen.has(resolved.schema)) {
        throw new Error(`Circular \`$ref\` to \`${schema.$ref}\`.`);
      }

      seen.add(resolved.schema);
      schema = resolved.schema as JsonSchema;
      baseId = resolved.id;
    }
  } catch (error) {
    schema = { type: ERROR_TYPE, description: (error as Error).message };
  }

  return createSchemaTree(schema, path, { baseId, name, required, contains });
}
