import React, { Component } from 'react';
import { Link } from 'react-router-dom';
import { arrayOf, bool, string } from 'prop-types';
import classNames from 'classnames';
import withStyles from '../../utils/withStyles';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import LinkIcon from 'mdi-react/LinkIcon';
import { notificationAddress, pagination } from '../../utils/prop-types';
import { VIEW_DENYLIST_PAGE_SIZE } from '../../utils/constants';
import { titleCase } from 'title-case';
import PaginatedDataTable from '../PaginatedDataTable';

const tableHeaders = [
  { id: 'notificationAddress', label: 'Address' },
  { id: 'notificationType', label: 'Type' },
];
const iconSize = 16;

@withStyles(theme => ({
  tableCell: {
    textDecoration: 'none',
  },
  listItemCell: {
    display: 'flex',
    justifyContent: 'space-between',
    width: '100%',
    padding: theme.spacing(1),
  },
  listLinkCell: {
    ...theme.mixins.hover,
    ...theme.mixins.listItemButton,
  },
}))
export default class DenylistTable extends Component {
  static propTypes = {
    /** One page of denylisted notification addresses. */
    addresses: arrayOf(notificationAddress).isRequired,
    /** A search term used to refine the list of notifications. */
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
      classes,
      addresses,
      searchTerm,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
    } = this.props;

    return (
      <PaginatedDataTable
        items={addresses}
        pageSize={VIEW_DENYLIST_PAGE_SIZE}
        page={page}
        loading={loading}
        hasNextPage={hasNextPage}
        hasPreviousPage={hasPreviousPage}
        onNextPage={onNextPage}
        onPreviousPage={onPreviousPage}
        headers={tableHeaders}
        initialSort={{ id: 'notificationAddress', direction: 'asc' }}
        noItemsMessage={
          searchTerm
            ? `No items for this page with search term ${searchTerm}.`
            : 'No denylisted addresses for this page.'
        }
        renderRow={address => (
          <TableRow key={address.notificationAddress}>
            <TableCell>
              <Link
                className={classes.tableCell}
                to={`/notify/denylist/${encodeURIComponent(
                  address.notificationAddress
                )}`}>
                <div
                  className={classNames(
                    classes.listItemCell,
                    classes.listLinkCell
                  )}>
                  {address.notificationAddress}
                  <LinkIcon size={iconSize} />
                </div>
              </Link>
            </TableCell>
            <TableCell>
              <div className={classes.listItemCell}>
                {titleCase(address.notificationType)}
              </div>
            </TableCell>
          </TableRow>
        )}
      />
    );
  }
}
