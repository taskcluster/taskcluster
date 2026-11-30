import Box from '@mui/material/Box';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import LinkIcon from 'mdi-react/LinkIcon';
import { parse, stringify } from 'qs';
import { useHistory, useLocation } from 'react-router-dom';
import type { TableHeader, TableSort } from '../../utils/useTableSort';
import DataTable from '../DataTable';
import DateTableCell from '../DateTableCell';
import StatusLabel from '../StatusLabel';
import TableCellItem from '../TableCellItem';

export interface WorkerTask {
  taskId: string;
  runId: number;
  state?: string;
  started?: string;
  resolved?: string;
  name?: string;
}

export interface WorkerTableProps {
  tasks: WorkerTask[];
}

const headers: TableHeader<WorkerTask>[] = [
  { id: 'state', label: 'State' },
  { id: 'name', label: 'Name' },
  { id: 'taskId', label: 'Task ID' },
  { id: 'started', label: 'Started' },
  { id: 'resolved', label: 'Resolved' },
];

const defaultSort: TableSort = { id: 'started', direction: 'desc' };

const sortFromSearch = (search: string): TableSort => {
  const { sortBy, sortDirection } = parse(search, { ignoreQueryPrefix: true });

  if (
    typeof sortBy !== 'string' ||
    !headers.some(header => header.id === sortBy) ||
    (sortDirection !== 'asc' && sortDirection !== 'desc')
  ) {
    return defaultSort;
  }

  return { id: sortBy, direction: sortDirection };
};

/**
 * Display a worker's recent task runs in a table.
 */
export default function WorkerTable({ tasks }: WorkerTableProps) {
  const location = useLocation();
  const history = useHistory();
  const handleSortChange = ({ id, direction }: TableSort) => {
    const query = parse(location.search, { ignoreQueryPrefix: true });

    history.replace({
      search: stringify(
        { ...query, sortBy: id, sortDirection: direction },
        { addQueryPrefix: true }
      ),
    });
  };

  return (
    <DataTable
      items={tasks}
      headers={headers}
      sort={sortFromSearch(location.search)}
      onSortChange={handleSortChange}
      renderRow={task => {
        const taskUrl = `/tasks/${task.taskId}/runs/${task.runId}`;

        return (
          <TableRow key={`${task.taskId}-${task.runId}`}>
            <TableCell>
              {task.state ? <StatusLabel state={task.state} /> : <em>n/a</em>}
            </TableCell>
            <TableCell>
              {task.name ? (
                <TableCellItem to={taskUrl} title={task.name}>
                  <Box
                    component="span"
                    sx={{
                      display: 'inline-block',
                      maxWidth: 250,
                      marginRight: 1,
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                      verticalAlign: 'middle',
                    }}>
                    {task.name}
                  </Box>
                  <LinkIcon size={16} />
                </TableCellItem>
              ) : (
                <em>n/a</em>
              )}
            </TableCell>
            <TableCell>
              <TableCellItem to={taskUrl}>
                {task.taskId}
                <LinkIcon size={16} />
              </TableCellItem>
            </TableCell>
            <DateTableCell date={task.started} />
            <DateTableCell date={task.resolved} />
          </TableRow>
        );
      }}
    />
  );
}
