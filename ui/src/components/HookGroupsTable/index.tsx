import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import type { TableHeader } from '../../utils/useTableSort';
import Link from '../../utils/Link';
import DataTable from '../DataTable';

export interface HookGroupsTableProps {
  hookGroups: string[];
  searchTerm?: string;
}

const headers: TableHeader<string>[] = [
  {
    id: 'hookGroupId',
    label: 'Hook Group ID',
    sortValue: hookGroupId => hookGroupId,
  },
];

export default function HookGroupsTable({
  hookGroups,
  searchTerm = '',
}: HookGroupsTableProps) {
  const filteredHookGroups = searchTerm
    ? hookGroups.filter(hookGroup =>
        hookGroup.toLowerCase().includes(searchTerm.toLowerCase())
      )
    : hookGroups;

  return (
    <DataTable
      items={filteredHookGroups}
      headers={headers}
      noItemsMessage="No hook groups match this search"
      renderRow={hookGroupId => (
        <TableRow key={hookGroupId}>
          <TableCell>
            <Link to={`/hooks/${hookGroupId}`}>{hookGroupId}</Link>
          </TableCell>
        </TableRow>
      )}
    />
  );
}
