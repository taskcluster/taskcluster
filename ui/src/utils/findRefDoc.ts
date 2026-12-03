import references from '../../../generated/references.json';

interface ReferenceEntry {
  filename: string;
  content: {
    $id?: string;
    $schema?: string;
    metadata?: { name: string; version: number };
    serviceName?: string;
    apiVersion?: string;
    [key: string]: unknown;
  };
}

interface FindRefDocOptions {
  type: string;
  serviceName: string;
  apiVersion?: string;
}

const entries: ReferenceEntry[] = references;

export default function findRefDoc({
  type,
  serviceName,
  apiVersion,
}: FindRefDocOptions) {
  const schemaEntry = entries.find(
    ({ content }) =>
      content.$schema === '/schemas/common/metadata-metaschema.json#' &&
      content.metadata?.name === type &&
      content.metadata.version === 0
  );

  if (!schemaEntry) {
    throw new Error(`No version 0 schema for reference type ${type}`);
  }

  const refEntry = entries.find(
    ({ content }) =>
      content.$schema === schemaEntry.content.$id &&
      content.serviceName === serviceName &&
      (!apiVersion || content.apiVersion === apiVersion)
  );

  if (!refEntry) {
    throw new Error(
      `No reference document found of type ${type} for service ${serviceName} ${
        apiVersion || '(no version)'
      }`
    );
  }

  return { filename: refEntry.filename, ref: refEntry.content };
}
