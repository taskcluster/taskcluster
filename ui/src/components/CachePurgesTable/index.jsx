import React, { Component } from 'react';
import { string, bool, arrayOf } from 'prop-types';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import DateDistance from '../DateDistance';
import PaginatedDataTable from '../PaginatedDataTable';
import { VIEW_CACHE_PURGES_PAGE_SIZE } from '../../utils/constants';
import { pagination, cachePurge } from '../../utils/prop-types';

/**
 * Display active cache purges in a table.
 */
export default class CachePurgesTable extends Component {
  static propTypes = {
    /** A flat array of cache purge objects. */
    cachePurges: arrayOf(cachePurge).isRequired,
    /** A search term to refine the list of cache purges. */
    searchTerm: string,
    loading: bool,
    ...pagination,
  };

  static defaultProps = {
    searchTerm: null,
    loading: false,
    hasNextPage: false,
    hasPreviousPage: false,
  };

  render() {
    const {
      cachePurges,
      searchTerm,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
    } = this.props;
    const filteredCachePurges = searchTerm
      ? cachePurges.filter(({ cacheName }) => cacheName.includes(searchTerm))
      : cachePurges;

    return (
      <PaginatedDataTable
        noItemsMessage={
          searchTerm
            ? `No items for this page with search term ${searchTerm}.`
            : undefined
        }
        size="medium"
        items={filteredCachePurges}
        pageSize={VIEW_CACHE_PURGES_PAGE_SIZE}
        page={page}
        loading={loading}
        hasNextPage={hasNextPage}
        hasPreviousPage={hasPreviousPage}
        onNextPage={onNextPage}
        onPreviousPage={onPreviousPage}
        headers={[
          { id: 'provisionerId', label: 'Provisioner ID' },
          { id: 'workerType', label: 'Worker Type' },
          { id: 'cacheName', label: 'Cache Name' },
          { id: 'before', label: 'Before' },
        ]}
        renderRow={({ provisionerId, workerType, cacheName, before }) => (
          <TableRow key={`${provisionerId}/${workerType}/${cacheName}`}>
            <TableCell>{provisionerId}</TableCell>
            <TableCell>{workerType}</TableCell>
            <TableCell>{cacheName}</TableCell>
            <TableCell>
              <DateDistance from={before} />
            </TableCell>
          </TableRow>
        )}
      />
    );
  }
}
