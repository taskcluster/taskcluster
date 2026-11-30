import { useState, type ReactNode } from 'react';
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
import { useDynamicRowHeight, useVirtualizer } from 'react-window';
import Spinner from '../Spinner';
import useTableSort, {
  isSortable,
  type TableHeader,
  type TableSortProps,
} from '../../utils/useTableSort';

/** Must be spread on the row's `TableRow` so that `lazyRender` can measure it. */
export interface PaginatedDataTableRowProps {
  ref: (element: HTMLTableRowElement | null) => void;
  'data-index': number;
}

export interface PaginatedDataTableProps<T> extends TableSortProps {
  items: T[];
  /** `rowProps` is only passed with `lazyRender`. */
  renderRow: (
    item: T,
    index: number,
    rowProps?: PaginatedDataTableRowProps
  ) => ReactNode;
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
  headers?: TableHeader<T>[];
  withoutTopPagination?: boolean;
  noItemsMessage?: string;
  size?: 'small' | 'medium';
  filter?: (item: T, value: string) => boolean;
  /** Only render rows that are visible in the viewport. */
  lazyRender?: boolean;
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
  withoutTopPagination = false,
  noItemsMessage = 'No items for this page.',
  size = 'small',
  filter,
  lazyRender = false,
  maxHeight,
  ...sortProps
}: PaginatedDataTableProps<T>) {
  const [filterValue, setFilterValue] = useState('');
  const colSpan = columnsSize || headers?.length || 1;
  const filtered = filter
    ? items.filter(item => filter(item, filterValue))
    : items;
  const {
    sorted: rows,
    sort,
    toggleSort,
  } = useTableSort(filtered, headers, sortProps);
  const showFilter = filter && items.length > 10;
  const count = (page + 1) * pageSize + (hasNextPage ? pageSize : 0);
  const [tableBody, setTableBody] = useState<HTMLTableSectionElement | null>(
    null
  );
  // TODO: Remove this once react-window 2.6.0 ships.
  // See https://github.com/bvaughn/react-window/pull/928
  const [estimatedRowHeight, setEstimatedRowHeight] = useState(48);
  const rowHeights = useDynamicRowHeight({
    defaultRowHeight: estimatedRowHeight,
  });
  const averageRowHeight = rowHeights.getAverageRowHeight();

  if (averageRowHeight !== estimatedRowHeight) {
    setEstimatedRowHeight(averageRowHeight);
  }

  const virtualizer = useVirtualizer({
    count: lazyRender ? rows.length : 0,
    element: tableBody,
    itemSize: rowHeights,
    scrollElement: 'window',
  });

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
    if (!lazyRender) {
      return rows.map((row, index) => renderRow(row, index));
    }

    const { items: virtualRows, totalSize, measureElement } = virtualizer;
    const last = virtualRows.at(-1);
    const spacer = (height: number) => (
      <TableRow aria-hidden>
        <TableCell
          colSpan={colSpan}
          sx={{ height: `${height}px`, padding: 0, border: 0 }}
        />
      </TableRow>
    );

    return (
      <>
        {spacer(virtualRows[0]?.offset ?? 0)}
        {virtualRows.map(({ index }) =>
          renderRow(rows[index], index, {
            ref: measureElement,
            'data-index': index,
          })
        )}
        {spacer(last ? totalSize - last.offset - last.size : 0)}
      </>
    );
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
          {headers && (
            <TableHead>
              <TableRow
                sx={
                  withoutTopPagination
                    ? undefined
                    : { height: theme => theme.spacing(4) }
                }>
                {headers.map(header => (
                  <TableCell
                    key={`table-header-${header.id}`}
                    sx={{ color: 'text.secondary' }}>
                    {isSortable(header) ? (
                      <TableSortLabel
                        active={header.id === sort?.id}
                        direction={
                          header.id === sort?.id ? sort.direction : 'desc'
                        }
                        onClick={() => toggleSort(header.id)}>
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
          <TableBody ref={setTableBody}>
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
