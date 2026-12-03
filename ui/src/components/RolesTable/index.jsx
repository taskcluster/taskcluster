import React, { Component } from 'react';
import { arrayOf, bool, func, string } from 'prop-types';
import withStyles from '../../utils/withStyles';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import DeleteIcon from 'mdi-react/DeleteIcon';
import Button from '../Button';
import PaginatedDataTable from '../PaginatedDataTable';
import WhitespaceHighlight from '../WhitespaceHighlight';
import { VIEW_ROLES_PAGE_SIZE } from '../../utils/constants';
import { pagination } from '../../utils/prop-types';
import Link from '../../utils/Link';

const iconSize = 16;

@withStyles(theme => ({
  roleIdLink: {
    display: 'flex',
    flexGrow: 1,
  },
  roleContainer: {
    paddingTop: theme.spacing(1.5),
    paddingBottom: theme.spacing(1.5),
    paddingLeft: theme.spacing(2),
    paddingRight: theme.spacing(2),
    display: 'flex',
    width: '100%',
    [theme.breakpoints.down('lg')]: {
      display: 'flex',
      paddingLeft: theme.spacing(2),
    },
  },
}))
export default class RolesTable extends Component {
  static propTypes = {
    roleIds: arrayOf(string).isRequired,
    searchTerm: string,
    loading: bool,
    ...pagination,
    onDialogActionOpen: func.isRequired,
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
      roleIds,
      searchTerm,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
      onDialogActionOpen,
    } = this.props;

    return (
      <PaginatedDataTable
        noItemsMessage={
          searchTerm
            ? `No items for this page with search term ${searchTerm}.`
            : undefined
        }
        items={roleIds}
        pageSize={VIEW_ROLES_PAGE_SIZE}
        page={page}
        loading={loading}
        hasNextPage={hasNextPage}
        hasPreviousPage={hasPreviousPage}
        onNextPage={onNextPage}
        onPreviousPage={onPreviousPage}
        filter={(roleId, filterValue) =>
          roleId.toLowerCase().includes(filterValue.toLowerCase())
        }
        headers={[
          { id: 'roleId', label: 'Role ID', sortValue: roleId => roleId },
        ]}
        lazyRender
        renderRow={(roleId, _index, rowProps) => (
          <TableRow key={roleId} {...rowProps} hover>
            <TableCell className={classes.roleContainer}>
              <Link
                className={classes.roleIdLink}
                to={`/auth/roles/${encodeURIComponent(roleId)}`}>
                <WhitespaceHighlight text={roleId} />
              </Link>
              <Button
                requiresAuth
                tooltip="Delete Role"
                size="small"
                onClick={() => onDialogActionOpen(roleId)}>
                <DeleteIcon size={iconSize} />
              </Button>
            </TableCell>
          </TableRow>
        )}
      />
    );
  }
}
