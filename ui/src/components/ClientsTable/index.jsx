import React, { Component } from 'react';
import { arrayOf, bool, func, shape, string } from 'prop-types';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import DeleteIcon from 'mdi-react/DeleteIcon';
import LinkIcon from 'mdi-react/LinkIcon';
import TableCellItem from '../TableCellItem';
import Button from '../Button';
import PaginatedDataTable from '../PaginatedDataTable';
import DateDistance from '../DateDistance';
import { VIEW_CLIENTS_PAGE_SIZE } from '../../utils/constants';
import { pagination } from '../../utils/prop-types';
import Link from '../../utils/Link';

const tableHeaders = [
  { id: 'clientId', label: 'Client ID' },
  { id: 'lastDateUsed', label: 'Last Date Used' },
  { id: 'actions', label: '', sortValue: null },
];

export default class ClientsTable extends Component {
  static propTypes = {
    clients: arrayOf(
      shape({
        clientId: string.isRequired,
        lastDateUsed: string,
      })
    ).isRequired,
    ...pagination,
    onDialogActionOpen: func.isRequired,
    searchTerm: string,
    loading: bool,
  };

  static defaultProps = {
    searchTerm: null,
    loading: false,
    hasNextPage: false,
    hasPreviousPage: false,
  };

  render() {
    const {
      clients,
      searchTerm,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
      onDialogActionOpen,
    } = this.props;
    const iconSize = 16;

    return (
      <PaginatedDataTable
        noItemsMessage={
          searchTerm
            ? `No items for this page with search term ${searchTerm}.`
            : undefined
        }
        items={clients}
        pageSize={VIEW_CLIENTS_PAGE_SIZE}
        page={page}
        loading={loading}
        hasNextPage={hasNextPage}
        hasPreviousPage={hasPreviousPage}
        onNextPage={onNextPage}
        onPreviousPage={onPreviousPage}
        headers={tableHeaders}
        initialSort={{ id: 'clientId', direction: 'asc' }}
        filter={(client, filterValue) =>
          String(client.clientId).includes(filterValue)
        }
        renderRow={client => (
          <TableRow key={client.clientId}>
            <TableCell width="100%">
              <Link to={`/auth/clients/${encodeURIComponent(client.clientId)}`}>
                <TableCellItem button>
                  {client.clientId}
                  <LinkIcon size={iconSize} />
                </TableCellItem>
              </Link>
            </TableCell>
            <TableCell>
              <DateDistance from={client.lastDateUsed} />
            </TableCell>
            <TableCell>
              <Button
                requiresAuth
                tooltipProps={{ title: 'Delete Client' }}
                size="small"
                onClick={() => onDialogActionOpen(client.clientId)}>
                <DeleteIcon size={iconSize} />
              </Button>
            </TableCell>
          </TableRow>
        )}
      />
    );
  }
}
