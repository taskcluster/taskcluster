import { useState, type CSSProperties, type Key, type ReactNode } from 'react';
import Box from '@mui/material/Box';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableHead from '@mui/material/TableHead';
import TableSortLabel from '@mui/material/TableSortLabel';
import TablePagination from '@mui/material/TablePagination';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import TextField from '@mui/material/TextField';
import InputAdornment from '@mui/material/InputAdornment';
import FilterIcon from 'mdi-react/FilterIcon';
import { WindowScroller, AutoSizer, List } from 'react-virtualized';
import Spinner from '../Spinner';

export type PaginatedDataTableHeader =
  | string
  | { id: string; label: ReactNode };

export interface PaginatedDataTableProps<T> {
  items: T[];
  /** With `lazyRender`, `style` and `key` must be applied to the row. */
  renderRow: (item: T, style: CSSProperties | null, key: Key) => ReactNode;
  pageSize: number;
  /** The zero-based index of the page currently displayed. */
  page: number;
  loading?: boolean;
  hasNextPage?: boolean;
  hasPreviousPage?: boolean;
  onNextPage: () => void;
  onPreviousPage: () => void;
  /** The number of columns, only needed when there are no `headers`. */
  columnsSize?: number;
  headers?: PaginatedDataTableHeader[];
  sortByHeader?: string | null;
  sortDirection?: 'asc' | 'desc' | null;
  onHeaderClick?: (id: string) => void;
  withoutTopPagination?: boolean;
  noItemsMessage?: string;
  size?: 'small' | 'medium';
  filter?: (item: T, value: string) => boolean;
  /**
   * Only render rows that are visible in the viewport. This only works on
   * single column tables, other columns won't line up with their headers.
   */
  lazyRender?: boolean;
  rowHeight?: number;
  maxHeight?: number;
}

/**
 * A paginated table over a plain array of items.
 *
 * Continuation tokens only ever point forwards,
 * so the caller owns the page and hands over one page at a time.
 * This component just reports which direction was clicked.
 */
export default function PaginatedDataTable<T>({
  items,
  renderRow,
  pageSize,
  page,
  loading = false,
  hasNextPage = false,
  hasPreviousPage = false,
  onNextPage,
  onPreviousPage,
  columnsSize,
  headers,
  sortByHeader,
  sortDirection,
  onHeaderClick,
  withoutTopPagination = false,
  noItemsMessage = 'No items for this page.',
  size = 'small',
  filter,
  lazyRender = false,
  rowHeight = 48,
  maxHeight,
}: PaginatedDataTableProps<T>) {
  const [filterValue, setFilterValue] = useState('');
  const normalizedHeaders = headers?.map(header =>
    typeof header === 'string' ? { id: header, label: header } : header
  );
  const colSpan = columnsSize || headers?.length || 1;
  const rows = filter ? items.filter(row => filter(row, filterValue)) : items;
  const showFilter = filter && items.length > 10;
  const count = (page + 1) * pageSize + (hasNextPage ? pageSize : 0);

  const renderTablePagination = () => {
    if (!hasNextPage && !hasPreviousPage) {
      return null;
    }

    if (loading) {
      return (
        <Box
          sx={{
            height: 56,
            minHeight: 56,
            paddingRight: '2px',
            display: 'flex',
            alignItems: 'center',
            flexDirection: 'row-reverse',
          }}>
          <Spinner size={24} />
        </Box>
      );
    }

    return (
      <TablePagination
        component="div"
        count={count}
        labelDisplayedRows={() => ''}
        rowsPerPage={pageSize}
        rowsPerPageOptions={[pageSize]}
        page={page}
        slotProps={{
          actions: {
            previousButton: { 'aria-label': 'Previous Page' },
            nextButton: { 'aria-label': 'Next Page' },
          },
        }}
        onPageChange={(_event, nextPage) =>
          nextPage > page ? onNextPage() : onPreviousPage()
        }
      />
    );
  };

  const renderRows = () => {
    if (lazyRender) {
      return (
        <WindowScroller>
          {({ height, isScrolling, onChildScroll, scrollTop }) => (
            <AutoSizer disableHeight>
              {({ width }) => (
                <List
                  width={width}
                  height={height}
                  autoHeight
                  isScrolling={isScrolling}
                  onScroll={onChildScroll}
                  scrollTop={scrollTop}
                  rowCount={rows.length}
                  rowHeight={rowHeight}
                  rowRenderer={({ index, style, key }) =>
                    renderRow(rows[index], style, key)
                  }
                />
              )}
            </AutoSizer>
          )}
        </WindowScroller>
      );
    }

    return rows.map((row, index) => renderRow(row, null, index));
  };

  return (
    <>
      {!withoutTopPagination && renderTablePagination()}
      {showFilter && (
        <TextField
          sx={{ mt: -1, mb: 1, mx: 2, width: '96%' }}
          hiddenLabel
          size="small"
          name="filter"
          variant="outlined"
          placeholder={`Filter ${items.length} rows..`}
          onChange={e => setFilterValue(e.target.value)}
          value={filterValue}
          slotProps={{
            input: {
              startAdornment: (
                <InputAdornment position="start">
                  <FilterIcon />
                </InputAdornment>
              ),
            },
          }}
        />
      )}
      <Box
        sx={{
          overflowX: 'auto',
          maxHeight,
          overflowY: maxHeight ? 'auto' : undefined,
        }}>
        <Table size={size}>
          {normalizedHeaders && (
            <TableHead>
              <TableRow
                sx={
                  withoutTopPagination
                    ? undefined
                    : { height: theme => theme.spacing(4) }
                }>
                {normalizedHeaders.map(header => (
                  <TableCell key={`table-header-${header.id}`}>
                    <TableSortLabel
                      sx={{ color: 'text.secondary' }}
                      active={header.id === sortByHeader}
                      direction={sortDirection || 'desc'}
                      onClick={() => onHeaderClick?.(header.id)}>
                      {header.label}
                    </TableSortLabel>
                  </TableCell>
                ))}
              </TableRow>
            </TableHead>
          )}
          <TableBody>
            {rows.length === 0 ? (
              <TableRow>
                <TableCell colSpan={colSpan}>
                  <em>
                    {filterValue
                      ? `No items for this page with search term ${filterValue}.`
                      : noItemsMessage}
                  </em>
                </TableCell>
              </TableRow>
            ) : (
              renderRows()
            )}
          </TableBody>
        </Table>
      </Box>
      {renderTablePagination()}
    </>
  );
}
