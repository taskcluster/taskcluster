import { useState, type ReactNode } from 'react';
import Box from '@mui/material/Box';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableSortLabel from '@mui/material/TableSortLabel';
import TableRow from '@mui/material/TableRow';
import TablePagination from '@mui/material/TablePagination';

const ROWS_PER_PAGE = 5;

export interface DataTableHeader {
  /** Identifies the column, e.g. in `onHeaderClick` and `sortByLabel`. */
  id: string;
  label: string;
}

export interface DataTableProps<T> {
  items: T[];
  /** Renders a single item as a `TableRow`. */
  renderRow: (item: T, index: number) => ReactNode;
  headers?: DataTableHeader[];
  onHeaderClick?: (header: DataTableHeader) => void;
  /** The `id` of the header currently sorted on. */
  sortByLabel?: string | null;
  sortDirection?: 'asc' | 'desc' | null;
  noItemsMessage?: string;
  /** Paginates `items` client-side, `ROWS_PER_PAGE` at a time. */
  paginate?: boolean;
  size?: 'small' | 'medium';
}

export default function DataTable<T>({
  items,
  renderRow,
  headers,
  onHeaderClick,
  sortByLabel,
  sortDirection,
  noItemsMessage = 'No items for this page.',
  paginate = false,
  size = 'small',
}: DataTableProps<T>) {
  const [page, setPage] = useState(0);
  const lastPage = Math.max(0, Math.ceil(items.length / ROWS_PER_PAGE) - 1);
  const currentPage = Math.min(page, lastPage);
  const elements = paginate
    ? items.slice(
        currentPage * ROWS_PER_PAGE,
        (currentPage + 1) * ROWS_PER_PAGE
      )
    : items;

  return (
    <>
      <Box sx={{ overflowX: 'auto' }}>
        <Table size={size}>
          {headers && (
            <TableHead>
              <TableRow>
                {headers.map(header => (
                  <TableCell key={`table-header-${header.id}`}>
                    <TableSortLabel
                      sx={{ color: 'text.secondary' }}
                      active={header.id === sortByLabel}
                      direction={sortDirection || 'desc'}
                      onClick={() => onHeaderClick?.(header)}>
                      {header.label}
                    </TableSortLabel>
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
