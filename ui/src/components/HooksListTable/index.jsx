import React, { Component } from 'react';
import { withRouter } from 'react-router-dom';
import classNames from 'classnames';
import { any, arrayOf, string } from 'prop-types';
import LinkIcon from 'mdi-react/LinkIcon';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import { Badge, Tooltip } from '@mui/material';
import DataTable from '../DataTable';
import TableCellItem from '../TableCellItem';
import Link from '../../utils/Link';
import StatusLabel from '../StatusLabel';
import DateDistance from '../DateDistance';
import { hookWithLastFire } from '../../utils/prop-types';
import CopyToClipboardTableCell from '../CopyToClipboardTableCell';

@withRouter
export default class HooksListTable extends Component {
  static propTypes = {
    searchTerm: string,
    hooks: arrayOf(hookWithLastFire).isRequired,
    classes: any,
  };

  static defaultProps = {
    searchTerm: '',
  };

  get filteredHooks() {
    const { hooks, searchTerm } = this.props;

    return searchTerm
      ? hooks.filter(
          ({ hookId, hookGroupId }) =>
            hookGroupId.includes(searchTerm) || hookId.includes(searchTerm)
        )
      : hooks;
  }

  renderTableRow = hook => {
    const { hookId, hookGroupId, schedule, bindings, lastFire } = hook;
    const hookUrl = `/hooks/${hookGroupId}/${encodeURIComponent(hookId)}`;
    const { classes } = this.props;
    const rowClasses = [];
    let error = null;

    if (lastFire?.error) {
      rowClasses.push(classes?.hasErrors);

      if (typeof lastFire.error === 'string') {
        try {
          const data = JSON.parse(lastFire.error);

          error = data?.body?.code;
        } catch (_err) {
          error = lastFire.error;
        }
      } else if (lastFire.error?.body?.code) {
        error = lastFire.error.body.code;
      }
    }

    if (!lastFire?.taskId && !lastFire?.error) {
      rowClasses.push(classes?.noFires);
    }

    return (
      <TableRow
        key={`${hookGroupId}/${hookId}`}
        className={classNames(rowClasses)}>
        <TableCell>
          <TableCellItem>{hookGroupId}</TableCellItem>
        </TableCell>

        <TableCell>
          <Link to={hookUrl}>{hookId}</Link>
        </TableCell>

        <TableCell>
          {schedule?.length || bindings?.length ? (
            <Link to={hookUrl}>
              <TableCellItem>
                <div style={{ display: 'flex', flexDirection: 'column' }}>
                  {schedule?.length ? (
                    <div>
                      {<code>{schedule[0]}</code>}
                      {schedule.length > 1 && (
                        <Tooltip
                          title={schedule
                            .slice(1, 10)
                            .map(b => <pre key={b}>{b}</pre>)}>
                          <Badge
                            badgeContent={`+${schedule.length - 1}`}
                            color="secondary"
                          />
                        </Tooltip>
                      )}
                    </div>
                  ) : undefined}
                  {bindings?.length ? (
                    <div>
                      {
                        <code>
                          {bindings[0].exchange.replace(
                            'exchange/taskcluster-',
                            ''
                          )}
                        </code>
                      }
                      {bindings.length > 1 && (
                        <Tooltip
                          title={bindings
                            .slice(1, 10)
                            .map(b => (
                              <pre key={b.exchange}>{b.exchange}</pre>
                            ))}>
                          <Badge
                            badgeContent={`+${bindings.length - 1}`}
                            color="secondary"
                          />
                        </Tooltip>
                      )}
                    </div>
                  ) : undefined}
                </div>
              </TableCellItem>
            </Link>
          ) : (
            <em>n/a</em>
          )}
        </TableCell>

        <TableCell>
          {lastFire?.taskId ? (
            <Link to={`/tasks/${lastFire.taskId}/runs/0`}>
              <TableCellItem button>
                <StatusLabel state={lastFire.taskState} />
                <span>
                  <LinkIcon size={16} />
                </span>
              </TableCellItem>
            </Link>
          ) : undefined}
          {error ? (
            <Link to={hookUrl}>
              <pre>{error}</pre>
            </Link>
          ) : undefined}
          {!lastFire?.taskId && !error && lastFire?.result ? (
            <span>{lastFire.result}</span>
          ) : undefined}
        </TableCell>

        <CopyToClipboardTableCell
          textToCopy={lastFire?.taskCreateTime}
          text={
            lastFire?.taskCreateTime ? (
              <DateDistance from={lastFire.taskCreateTime} />
            ) : undefined
          }
        />
      </TableRow>
    );
  };

  render() {
    const headers = [
      { label: 'Hook Group ID', id: 'hookGroupId', type: 'string' },
      { label: 'Hook ID', id: 'hookId', type: 'string' },
      {
        label: 'Schedule / Binding',
        id: 'schedule.0',
        type: 'string',
        sortValue: hook => hook.schedule?.[0],
      },
      {
        label: 'Last Fire State',
        id: 'lastFire.taskState',
        type: 'string',
        sortValue: hook => hook.lastFire?.taskState,
      },
      {
        label: 'Last Fire Time',
        id: 'lastFire.taskCreateTime',
        type: 'string',
        sortValue: hook => hook.lastFire?.taskCreateTime,
      },
    ];

    return (
      <DataTable
        items={this.filteredHooks}
        renderRow={this.renderTableRow}
        headers={headers}
      />
    );
  }
}
