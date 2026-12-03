import React, { useState, Fragment } from 'react';
import { arrayOf } from 'prop-types';
import Header from '../Header';
import SchemaTable from '../SchemaTable';
import Code from '../../../Code';
import { schema } from '../../utils/prop-types';
import { createSchemaTree } from '../../utils/schemaTree';

const NULL_SCHEMA = { type: 'null' };

function SchemaViewer({ schema = NULL_SCHEMA, references = [] }) {
  /**
   * Create a tree structure based on the given schema.
   * This acts as an intermediary data structure to define the overall
   * structure the schemaTable component will create based upon.
   * the entire tree structure will be updated to re-create and re-render
   * the schema table when a $ref is expanded or shrunk.
   */
  const [schemaTree, setSchemaTree] = useState(createSchemaTree(schema));
  /**
   * Track the mode of the schema viewer.
   * By default, the mode is set to a table mode to display a schemaTable.
   * If the mode is set to a source mode, displays the schema source instead.
   */
  const [sourceMode, setSourceMode] = useState(false);
  /**
   * Create a reference map where all the references schemas are stored
   * in ($id, schema) key-value format. This will be used as a database
   * to which the schema viewer can refer to when expanding a $ref.
   */
  const referenceMap = references.reduce((acc, schema) => {
    acc[schema.$id] = schema;
    return acc;
  }, {});

  function handleViewToggle() {
    setSourceMode(prev => !prev);
  }

  return (
    <Fragment>
      <Header
        schema={schema}
        sourceMode={sourceMode}
        toggleMode={handleViewToggle}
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
    </Fragment>
  );
}

SchemaViewer.propTypes = {
  /** Schema input given to render */
  schema,
  references: arrayOf(schema),
};

export default React.memo(SchemaViewer);
