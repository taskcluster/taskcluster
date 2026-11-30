import { useState, type ReactNode } from 'react';
import Box from '@mui/material/Box';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableSortLabel from '@mui/material/TableSortLabel';
import TableRow from '@mui/material/TableRow';
import TablePagination from '@mui/material/TablePagination';
import compare from '../../utils/sort';

const ROWS_PER_PAGE = 5;

type SortDirection = 'asc' | 'desc';

export interface DataTableSort {
  /** The `id` of the header to sort on. */
  id: string;
  direction: SortDirection;
}

export interface DataTableHeader<T> {
  id: string;
  label: string;
  /**
   * The value this column sorts on. Defaults to `item[id]`, `null` if unsortable
   */
  sortValue?: ((item: T) => unknown) | null;
}

export interface DataTableProps<T> {
  items: T[];
  /** Renders a single item as a `TableRow`. */
  renderRow: (item: T, index: number) => ReactNode;
  headers?: DataTableHeader<T>[];
  initialSort?: DataTableSort;
  /**
   * Makes the sort controlled (e.g. to persist it in the URL). `onSortChange`
   * is then responsible for updating `this.sort`
   */
  sort?: DataTableSort | null;
  onSortChange?: (sort: DataTableSort) => void;
  noItemsMessage?: string;
  /** Paginates `items` client-side, `ROWS_PER_PAGE` at a time. */
  paginate?: boolean;
  size?: 'small' | 'medium';
}

export default function DataTable<T>({
  items,
  renderRow,
  headers,
  initialSort,
  sort: controlledSort,
  onSortChange,
  noItemsMessage = 'No items for this page.',
  paginate = false,
  size = 'small',
}: DataTableProps<T>) {
  const [page, setPage] = useState(0);
  const [internalSort, setInternalSort] = useState(initialSort);
  const sort =
    controlledSort === undefined ? internalSort : (controlledSort ?? undefined);
  const sortValueOf = (header: DataTableHeader<T>) =>
    header.sortValue === undefined
      ? (item: T) => (item as Record<string, unknown>)[header.id]
      : header.sortValue;
  const sortHeader = headers?.find(header => header.id === sort?.id);
  const sortValue = sortHeader && sortValueOf(sortHeader);
  const sorted =
    sort && sortValue
      ? [...items].sort((a, b) => {
          const result = compare(sortValue(a), sortValue(b));

          return sort.direction === 'desc' ? -result : result;
        })
      : items;
  const lastPage = Math.max(0, Math.ceil(items.length / ROWS_PER_PAGE) - 1);
  const currentPage = Math.min(page, lastPage);
  const elements = paginate
    ? sorted.slice(
        currentPage * ROWS_PER_PAGE,
        (currentPage + 1) * ROWS_PER_PAGE
      )
    : sorted;
  const handleHeaderClick = (id: string) => {
    const next: DataTableSort =
      sort?.id === id
        ? { id, direction: sort.direction === 'desc' ? 'asc' : 'desc' }
        : { id, direction: 'desc' };

    if (controlledSort === undefined) {
      setInternalSort(next);
    }

    onSortChange?.(next);
  };

  return (
    <>
      <Box sx={{ overflowX: 'auto' }}>
        <Table size={size}>
          {headers && (
            <TableHead>
              <TableRow>
                {headers.map(header => (
                  <TableCell
                    key={`table-header-${header.id}`}
                    sx={{ color: 'text.secondary' }}>
                    {sortValueOf(header) ? (
                      <TableSortLabel
                        active={header.id === sort?.id}
                        direction={
                          header.id === sort?.id ? sort.direction : 'desc'
                        }
                        onClick={() => handleHeaderClick(header.id)}>
                        {header.label}
                      </TableSortLabel>
                    ) : (
                      header.label
                    )}
                  </TableCell>
                ))}
              </TableRow>
            </TableHead>
          )}
          <TableBody>
            {elements.length === 0 ? (
              <TableRow>
                <TableCell colSpan={headers?.length}>
                  <em>{noItemsMessage}</em>
                </TableCell>
              </TableRow>
            ) : (
              elements.map(renderRow)
            )}
          </TableBody>
        </Table>
      </Box>
      {paginate && (
        <TablePagination
          labelDisplayedRows={() => ''}
          component="div"
          count={items.length}
          rowsPerPage={ROWS_PER_PAGE}
          rowsPerPageOptions={[ROWS_PER_PAGE]}
          page={currentPage}
          slotProps={{
            actions: {
              previousButton: { 'aria-label': 'Previous Page' },
              nextButton: { 'aria-label': 'Next Page' },
            },
          }}
          onPageChange={(_event, newPage) => setPage(newPage)}
        />
      )}
    </>
  );
}
