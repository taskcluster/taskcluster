import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import LinkIcon from 'mdi-react/LinkIcon';
import { parse, stringify } from 'qs';
import { useHistory, useLocation } from 'react-router-dom';
import type { ProvisionerCounts } from '../../utils/aggregateCountsByProvisioner';
import type { TableHeader, TableSort } from '../../utils/useTableSort';
import DataTable from '../DataTable';
import DateDistance from '../DateDistance';
import TableCellItem from '../TableCellItem';

export interface Provisioner {
  provisionerId: string;
  lastDateActive: string;
  expires: string;
}

export interface ProvisionerDetailsTableProps {
  provisioners: Provisioner[];
  /** Totals by provisionerId. */
  counts: Record<string, ProvisionerCounts> | 'loading' | 'failed';
}

type CountColumn = keyof ProvisionerCounts;

const COUNT_COLUMNS: CountColumn[] = [
  'pendingTasks',
  'claimedTasks',
  'workerTypeCount',
];

export default function ProvisionerDetailsTable({
  provisioners,
  counts,
}: ProvisionerDetailsTableProps) {
  const location = useLocation();
  const history = useHistory();
  const query = parse(location.search, { ignoreQueryPrefix: true });
  const sort: TableSort | null =
    typeof query.sortBy === 'string'
      ? {
          id: query.sortBy,
          direction: query.sortDirection === 'desc' ? 'desc' : 'asc',
        }
      : null;
  const getCount = (provisioner: Provisioner, key: CountColumn) => {
    if (counts === 'loading' || counts === 'failed') {
      return counts;
    }

    const totals = counts[provisioner.provisionerId];

    // A provisioner with no unexpired task queues has nothing to count.
    return totals ? totals[key] : 0;
  };
  // Loading and failed counts sort below real counts.
  const countSortValue = (key: CountColumn) => (provisioner: Provisioner) => {
    const count = getCount(provisioner, key);

    return typeof count === 'number' ? count : -1;
  };
  const headers: TableHeader<Provisioner>[] = [
    { id: 'provisionerId', label: 'Provisioner' },
    { id: 'lastDateActive', label: 'Last Active' },
    { id: 'expires', label: 'Expires' },
    {
      id: 'pendingTasks',
      label: 'Pending Tasks',
      sortValue: countSortValue('pendingTasks'),
    },
    {
      id: 'claimedTasks',
      label: 'Claimed Tasks',
      sortValue: countSortValue('claimedTasks'),
    },
    {
      id: 'workerTypeCount',
      label: 'Worker Types',
      sortValue: countSortValue('workerTypeCount'),
    },
  ];
  const handleSortChange = ({ id, direction }: TableSort) => {
    history.replace({
      search: stringify(
        { ...query, sortBy: id, sortDirection: direction },
        { addQueryPrefix: true }
      ),
    });
  };

  return (
    <DataTable
      items={provisioners}
      headers={headers}
      sort={sort}
      onSortChange={handleSortChange}
      renderRow={provisioner => (
        <TableRow key={provisioner.provisionerId}>
          <TableCell>
            <TableCellItem
              to={`/provisioners/${provisioner.provisionerId}`}
              title={`Explore worker types for ${provisioner.provisionerId}`}>
              {provisioner.provisionerId}
              <LinkIcon size={16} />
            </TableCellItem>
          </TableCell>
          <TableCell>
            <DateDistance from={provisioner.lastDateActive} />
          </TableCell>
          <TableCell>
            <DateDistance from={provisioner.expires} />
          </TableCell>
          {COUNT_COLUMNS.map(key => {
            const count = getCount(provisioner, key);

            return (
              <TableCell key={key}>
                {count === 'loading' ? '' : count === 'failed' ? 'n/a' : count}
              </TableCell>
            );
          })}
        </TableRow>
      )}
    />
  );
}
