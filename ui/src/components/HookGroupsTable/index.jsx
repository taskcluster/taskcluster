import React, { Component } from 'react';
import { withRouter } from 'react-router-dom';
import { any, arrayOf, string } from 'prop-types';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import DataTable from '../DataTable';
import Link from '../../utils/Link';

@withRouter
export default class HookGroupsTable extends Component {
  static propTypes = {
    searchTerm: string,
    hookGroups: arrayOf(string).isRequired,
    classes: any,
  };

  static defaultProps = {
    searchTerm: '',
  };

  get filteredHookGroups() {
    const { hookGroups, searchTerm } = this.props;

    return searchTerm
      ? hookGroups.filter(hookGroup =>
          hookGroup.toLowerCase().includes(searchTerm.toLowerCase())
        )
      : hookGroups;
  }

  renderTableRow = hookGroupId => {
    const hookGroupUrl = `/hooks/${hookGroupId}`;

    return (
      <TableRow key={hookGroupId}>
        <TableCell>
          <Link to={hookGroupUrl}>{hookGroupId}</Link>
        </TableCell>
      </TableRow>
    );
  };

  render() {
    const headers = [
      {
        label: 'Hook Group ID',
        id: 'hookGroupId',
        type: 'string',
        sortValue: hookGroupId => hookGroupId,
      },
    ];

    return (
      <DataTable
        items={this.filteredHookGroups}
        renderRow={this.renderTableRow}
        headers={headers}
      />
    );
  }
}
