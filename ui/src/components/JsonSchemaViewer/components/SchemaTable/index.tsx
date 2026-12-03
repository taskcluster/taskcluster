import { Fragment, useState } from 'react';
import {
  COMBINATION_TYPES,
  LITERAL_TYPES,
  NESTED_TYPES,
} from '../../utils/constants';
import { expandRef, isRef, type SchemaNode } from '../../utils/schemaTree';
import LeftCell from './LeftCell';
import RightCell from './RightCell';
import TableLayout, { TableRow } from './TableLayout';

type References = Record<string, unknown>;

interface Toggle {
  expanded: boolean;
  onToggle: () => void;
}

function Row({ node, toggle }: { node: SchemaNode; toggle?: Toggle }) {
  return (
    <TableRow
      left={
        <LeftCell
          name={node.name}
          type={node.type}
          required={node.required}
          contains={node.contains}
          depth={node.path.length}
          expanded={toggle?.expanded}
          onToggle={toggle?.onToggle}
        />
      }
      right={
        <RightCell schema={node.schema} requirements={node.requirements} />
      }
    />
  );
}

/**
 * Create a literal row for displaying descriptive rows.
 * This is only used to create rows for the following:
 * - a closing row for nested types (arrays and objects) to display a
 *   close bracket symbol
 * - a separator row for combination types (allOf, anyOf, oneOf, not)
 *   to visually separate options.
 */
function LiteralRow({ type, depth }: { type: string; depth: number }) {
  return (
    <TableRow
      left={<LeftCell type={LITERAL_TYPES[type]} depth={depth} />}
      right={null}
    />
  );
}

/**
 * Depending on whether the $ref is expanded,
 * create either a default collapsed version of a refRow
 * or an expanded version of possibly multiple rows.
 */
function RefRows({
  node,
  references,
}: {
  node: SchemaNode;
  references: References;
}) {
  const [expandedNode, setExpandedNode] = useState<SchemaNode | null>(null);
  const onToggle = () =>
    setExpandedNode(prev => (prev ? null : expandRef(node, references)));

  return (
    <>
      <Row
        node={expandedNode ?? node}
        toggle={{ expanded: Boolean(expandedNode), onToggle }}
      />
      {expandedNode && (
        <ChildRows node={expandedNode} references={references} />
      )}
    </>
  );
}

function ChildRows({
  node,
  references,
}: {
  node: SchemaNode;
  references: References;
}) {
  const { type, path, children } = node;
  const isCombination =
    typeof type === 'string' && COMBINATION_TYPES.includes(type);
  const isNested = typeof type === 'string' && NESTED_TYPES.includes(type);

  return (
    <>
      {children.map((child, i) => (
        <Fragment key={child.path.join('.')}>
          {isCombination && i > 0 && (
            <LiteralRow type={type} depth={path.length + 1} />
          )}
          <NodeRows node={child} references={references} />
        </Fragment>
      ))}
      {isNested && <LiteralRow type={type} depth={path.length} />}
    </>
  );
}

function NodeRows({
  node,
  references,
}: {
  node: SchemaNode;
  references: References;
}) {
  if (isRef(node)) {
    return <RefRows node={node} references={references} />;
  }

  return (
    <>
      <Row node={node} />
      <ChildRows node={node} references={references} />
    </>
  );
}

export interface SchemaTableProps {
  schemaTree: SchemaNode;
  references: References;
}

export default function SchemaTable({
  schemaTree,
  references,
}: SchemaTableProps) {
  return (
    <TableLayout>
      <NodeRows node={schemaTree} references={references} />
    </TableLayout>
  );
}
