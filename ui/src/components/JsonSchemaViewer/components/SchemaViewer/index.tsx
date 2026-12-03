import { memo, useMemo, useState } from 'react';
import Code from '../../../Code';
import type { JsonSchema } from '../../types';
import { createSchemaTree } from '../../utils/schemaTree';
import Header from '../Header';
import SchemaTable from '../SchemaTable';

export interface SchemaViewerProps {
  /** Its `$id` is the base for resolving relative `$ref`s. */
  schema: JsonSchema & { $id: string };
  references?: JsonSchema[];
}

function SchemaViewer({ schema, references = [] }: SchemaViewerProps) {
  /**
   * Create a tree structure based on the given schema.
   * This acts as an intermediary data structure to define the overall
   * structure the schemaTable component will create based upon.
   * the entire tree structure will be updated to re-create and re-render
   * the schema table when a $ref is expanded or shrunk.
   */
  const [schemaTree, setSchemaTree] = useState(() => createSchemaTree(schema));
  const [sourceMode, setSourceMode] = useState(false);
  /**
   * Create a reference map where all the references schemas are stored
   * in ($id, schema) key-value format. This will be used as a database
   * to which the schema viewer can refer to when expanding a $ref.
   */
  const referenceMap = useMemo(
    () => Object.fromEntries(references.map(ref => [ref.$id, ref])),
    [references]
  );

  return (
    <>
      <Header
        schema={schema}
        sourceMode={sourceMode}
        toggleMode={() => setSourceMode(prev => !prev)}
      />
      {sourceMode ? (
        <Code language="json">{JSON.stringify(schema, null, 2)}</Code>
      ) : (
        <SchemaTable
          schemaTree={schemaTree}
          setSchemaTree={setSchemaTree}
          references={referenceMap}
        />
      )}
    </>
  );
}

export default memo(SchemaViewer);
