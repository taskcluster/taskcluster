import React, { Component } from 'react';
import { arrayOf, bool } from 'prop-types';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import LinkIcon from 'mdi-react/LinkIcon';
import TableCellItem from '../TableCellItem';
import PaginatedDataTable from '../PaginatedDataTable';
import { VIEW_NAMESPACES_PAGE_SIZE } from '../../utils/constants';
import Link from '../../utils/Link';
import { namespace, pagination } from '../../utils/prop-types';

const iconSize = 16;

/**
 * Display index namespaces in a table.
 */
export default class IndexNamespacesTable extends Component {
  static propTypes = {
    /** A page of index namespaces. */
    namespaces: arrayOf(namespace).isRequired,
    /** Whether the page currently displayed is still being fetched. */
    loading: bool,
    ...pagination,
  };

  static defaultProps = {
    loading: false,
    hasNextPage: false,
    hasPreviousPage: false,
  };

  render() {
    const {
      namespaces,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
    } = this.props;

    return (
      <PaginatedDataTable
        items={namespaces}
        pageSize={VIEW_NAMESPACES_PAGE_SIZE}
        page={page}
        loading={loading}
        hasNextPage={hasNextPage}
        hasPreviousPage={hasPreviousPage}
        onNextPage={onNextPage}
        onPreviousPage={onPreviousPage}
        headers={[{ id: 'name', label: 'Name' }]}
        renderRow={({ name, namespace }) => (
          <TableRow key={name}>
            <TableCell>
              <Link to={`/tasks/index/${encodeURIComponent(namespace)}`}>
                <TableCellItem button>
                  {name}
                  <LinkIcon size={iconSize} />
                </TableCellItem>
              </Link>
            </TableCell>
          </TableRow>
        )}
      />
    );
  }
}
