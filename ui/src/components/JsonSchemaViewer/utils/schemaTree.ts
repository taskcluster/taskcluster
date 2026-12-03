import type { JsonSchema } from '../types';
import {
  ANNOTATION_KEYWORDS,
  COMBINATION_TYPES,
  ERROR_TYPE,
  REF_TYPE,
} from './constants';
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
  requirements?: Requirement[];
}

export interface Requirement {
  keyword: string;
  /** The `required` names of each option. */
  options: string[][];
}

type NodeContext = Partial<
  Pick<SchemaNode, 'baseId' | 'name' | 'required' | 'contains'>
> & {
  inheritedType?: SchemaNode['type'];
};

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
 * The `required` names of each option of a combination, if its options only
 * have `required`, e.g. `oneOf: [{ required: ['a'] }, { required: ['b'] }]`.
 */
function requiredOnly(combination: unknown) {
  const options = Array.isArray(combination) ? combination : [combination];
  const isRequiredOnly = options.every(
    option =>
      typeof option === 'object' &&
      option !== null &&
      Object.keys(option).length === 1 &&
      'required' in option &&
      Array.isArray(option.required)
  );

  return isRequiredOnly
    ? options.map(option => option.required as string[])
    : undefined;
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
  const { inheritedType, ...nodeContext } = context;
  const node: SchemaNode = {
    ...nodeContext,
    schema,
    type: schemaType(schema) ?? inheritedType,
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
      addChild(option, { inheritedType });
    }

    return node;
  }

  if (node.type === 'array') {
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

  // Combinations next to a type, e.g. `{ type: 'string', anyOf: [...] }`
  for (const keyword of COMBINATION_TYPES) {
    if (!(keyword in schema)) {
      continue;
    }

    const options = requiredOnly(schema[keyword]);

    if (options) {
      node.requirements = [...(node.requirements ?? []), { keyword, options }];
    } else {
      addChild({ [keyword]: schema[keyword] }, { inheritedType: node.type });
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
  const annotations: JsonSchema = {};

  try {
    while ('$ref' in schema) {
      for (const keyword of ANNOTATION_KEYWORDS) {
        if (keyword in schema && !(keyword in annotations)) {
          annotations[keyword] = schema[keyword];
        }
      }

      const resolved = resolveRef(schema.$ref as string, baseId, references);

      if (seen.has(resolved.schema)) {
        throw new Error(`Circular \`$ref\` to \`${schema.$ref}\`.`);
      }

      seen.add(resolved.schema);
      schema = resolved.schema as JsonSchema;
      baseId = resolved.id;
    }

    schema = { ...schema, ...annotations };
  } catch (error) {
    schema = { type: ERROR_TYPE, description: (error as Error).message };
  }

  return createSchemaTree(schema, path, { baseId, name, required, contains });
}
