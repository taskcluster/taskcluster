import jsonSchemaDraft06 from 'ajv/lib/refs/json-schema-draft-06.json';
import references from '../../../../generated/references.json';
import ErrorPanel from '../ErrorPanel';
import SchemaViewer from '../JsonSchemaViewer';
import type { JsonSchema } from '../JsonSchemaViewer/types';

export interface SchemaTableProps {
  // The $id of the schema to render
  schema: string;
}

type Schema = JsonSchema & { $id: string };

const documents: { content: JsonSchema }[] = references;
const schemas: Schema[] = [
  ...documents
    .map(({ content }) => content)
    .filter((content): content is Schema => typeof content.$id === 'string'),
  // Local copy of the json-schema schema, since TC schemas $refer to it
  jsonSchemaDraft06,
];

export default function SchemaTable({ schema }: SchemaTableProps) {
  const content = schemas.find(({ $id }) => $id === schema);

  if (!content) {
    return <ErrorPanel error={`Cannot find ${schema}.`} />;
  }

  return <SchemaViewer schema={content} references={schemas} />;
}
