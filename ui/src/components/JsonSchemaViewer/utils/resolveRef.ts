/**
 * Fetch the reference schema defined by the $ref
 *
 * @param ref the $ref value
 * @param baseId $id of the schema the $ref is in
 * @param references collection of schema references
 * @returns $ref schema, and the $id of the schema it was found in
 */
export default function resolveRef(
  ref: string,
  baseId: string,
  references: Record<string, unknown>
) {
  // `URL` needs an absolute base, and our `$id`s are root-relative.
  const url = new URL(ref, new URL(baseId, 'file:'));
  const pointer = decodeURIComponent(url.hash.slice(1));

  url.hash = '';

  const id = `${url.protocol === 'file:' ? url.pathname : url.href}#`;
  let schema = references[id];

  if (schema === undefined) {
    throw new Error(`Cannot find reference to \`${id}\`.`);
  }

  for (const key of pointer.split('/').slice(1)) {
    if (
      typeof schema !== 'object' ||
      schema === null ||
      !Object.hasOwn(schema, key)
    ) {
      throw new Error(`Cannot find \`${pointer}\` in \`${id}\`.`);
    }

    schema = (schema as Record<string, unknown>)[key];
  }

  return { id, schema };
}
