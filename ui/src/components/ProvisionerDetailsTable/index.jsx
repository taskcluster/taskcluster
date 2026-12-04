import React, { Component } from 'react';
import { arrayOf, object } from 'prop-types';
import LinkIcon from 'mdi-react/LinkIcon';
import { withRouter } from 'react-router-dom';
import { parse, stringify } from 'qs';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import TableCellItem from '../TableCellItem';
import DataTable from '../DataTable';
import DateDistance from '../DateDistance';
import { provisioner } from '../../utils/prop-types';

const COUNT_COLUMNS = ['pendingTasks', 'claimedTasks', 'workerTypeCount'];

@withRouter
export default class ProvisionerDetailsTable extends Component {
  static propTypes = {
    provisioners: arrayOf(provisioner).isRequired,
    /**
     * Totals by provisionerId. undefined means the counts are still loading,
     * null that they failed.
     */
    counts: object,
  };

  // Loading and failed counts sort below real counts.
  countSortValue = key => provisioner => {
    const count = this.getCount(provisioner, key);

    return typeof count === 'number' ? count : -1;
  };

  handleSortChange = ({ id, direction }) => {
    const query = parse(this.props.location.search.slice(1));

    query.sortBy = id;
    query.sortDirection = direction;
    this.props.history.replace({
      search: stringify(query, { addQueryPrefix: true }),
    });
  };

  getCount = (provisioner, key) => {
    const { counts } = this.props;

    if (!counts) {
      return counts;
    }

    const totals = counts[provisioner.provisionerId];

    // A provisioner with no unexpired task queues has nothing to count.
    return totals ? totals[key] : 0;
  };

  renderCount = (provisioner, key) => {
    const count = this.getCount(provisioner, key);

    return count === undefined ? '' : (count ?? 'n/a');
  };

  renderTableRow = provisioner => {
    const iconSize = 16;

    return (
      <TableRow key={`${provisioner.provisionerId}`}>
        <TableCell>
          <TableCellItem
            to={`/provisioners/${provisioner.provisionerId}`}
            title={`Explore worker types for ${provisioner.provisionerId}`}>
            {provisioner.provisionerId}
            <LinkIcon size={iconSize} />
          </TableCellItem>
        </TableCell>
        <TableCell>
          <DateDistance from={provisioner.lastDateActive} />
        </TableCell>
        <TableCell>
          <DateDistance from={provisioner.expires} />
        </TableCell>
        {COUNT_COLUMNS.map(key => (
          <TableCell key={key}>{this.renderCount(provisioner, key)}</TableCell>
        ))}
      </TableRow>
    );
  };

  render() {
    const { provisioners } = this.props;
    const query = parse(this.props.location.search.slice(1));
    const sort = query.sortBy
      ? { id: query.sortBy, direction: query.sortDirection }
      : null;
    const headers = [
      { label: 'Provisioner', id: 'provisionerId', type: 'string' },
      { label: 'Last Active', id: 'lastDateActive', type: 'string' },
      { label: 'Expires', id: 'expires', type: 'string' },
      {
        label: 'Pending Tasks',
        id: 'pendingTasks',
        type: 'number',
        sortValue: this.countSortValue('pendingTasks'),
      },
      {
        label: 'Claimed Tasks',
        id: 'claimedTasks',
        type: 'number',
        sortValue: this.countSortValue('claimedTasks'),
      },
      {
        label: 'Worker Types',
        id: 'workerTypeCount',
        type: 'number',
        sortValue: this.countSortValue('workerTypeCount'),
      },
    ];

    return (
      <DataTable
        items={provisioners}
        sort={sort}
        onSortChange={this.handleSortChange}
        renderRow={this.renderTableRow}
        headers={headers}
      />
    );
  }
}
