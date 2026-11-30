import React, { Component } from 'react';
import { withRouter } from 'react-router-dom';
import { parse, stringify } from 'qs';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import LinkIcon from 'mdi-react/LinkIcon';
import withStyles from '../../utils/withStyles';
import CopyToClipboardTableCell from '../CopyToClipboardTableCell';
import TableCellItem from '../TableCellItem';
import DateDistance from '../DateDistance';
import DataTable from '../DataTable';
import StatusLabel from '../StatusLabel';
import { worker } from '../../utils/prop-types';
import Link from '../../utils/Link';

@withRouter
@withStyles(theme => ({
  dateListItem: {
    marginLeft: theme.spacing(-1),
    padding: theme.spacing(1),
  },
  taskName: {
    marginRight: theme.spacing(1),
    maxWidth: 250,
    whiteSpace: 'nowrap',
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    verticalAlign: 'middle',
    display: 'inline-block',
  },
  infoButton: {
    marginLeft: theme.spacing(-2),
    marginRight: theme.spacing(1),
  },
}))
/**
 * Display relevant information about a worker in a table.
 */
export default class WorkerTable extends Component {
  static defaultProps = {
    worker: null,
  };

  static propTypes = {
    /** A worker response. */
    worker,
  };

  get tasks() {
    const { worker } = this.props;

    if (!worker) {
      return [];
    }

    return worker.recentTasks.map((recentTask, index) => ({
      // Sometimes a run expires so we try to get at least the taskId
      ...(recentTask.taskId ? { taskId: recentTask.taskId } : null),
      ...recentTask.run,
      ...(worker.latestTasks[index]
        ? worker.latestTasks[index].metadata
        : null),
    }));
  }

  handleSortChange = ({ id, direction }) => {
    const query = parse(this.props.location.search.slice(1));

    query.sortBy = id;
    query.sortDirection = direction;
    this.props.history.replace({
      search: stringify(query, { addQueryPrefix: true }),
    });
  };

  componentDidMount() {
    const query = parse(this.props.location.search.slice(1));

    if (query.sortBy) {
      return;
    }

    this.props.history.replace({
      search: stringify(
        { sortBy: 'started', sortDirection: 'desc' },
        { addQueryPrefix: true }
      ),
    });
  }

  render() {
    const { classes } = this.props;
    const query = parse(this.props.location.search.slice(1));
    const sort = query.sortBy
      ? { id: query.sortBy, direction: query.sortDirection }
      : { id: 'started', direction: 'desc' };
    const iconSize = 16;
    const headers = [
      { label: 'State', id: 'state', type: 'string' },
      {
        label: 'Name',
        id: 'name',
        type: 'string',
      },
      {
        label: 'Task ID',
        id: 'taskId',
        type: 'string',
      },
      {
        label: 'Started',
        id: 'started',
        type: 'string',
      },

      {
        label: 'Resolved',
        id: 'resolved',
        type: 'string',
      },
    ];

    return (
      <DataTable
        items={this.tasks}
        renderRow={task => (
          <TableRow key={`recent-task-${task.taskId}-${task.runId}`}>
            <TableCell>
              {task.state ? <StatusLabel state={task.state} /> : <em>n/a</em>}
            </TableCell>
            <TableCell>
              {task.name ? (
                <Link to={`/tasks/${task.taskId}/runs/${task.runId}`}>
                  <TableCellItem button>
                    <div className={classes.taskName}>{task.name}</div>
                    <LinkIcon size={iconSize} />
                  </TableCellItem>
                </Link>
              ) : (
                <em>n/a</em>
              )}
            </TableCell>
            <TableCell>
              <Link to={`/tasks/${task.taskId}/runs/${task.runId}`}>
                <TableCellItem button>
                  {task.taskId}
                  <LinkIcon size={iconSize} />
                </TableCellItem>
              </Link>
            </TableCell>
            {task.started ? (
              <CopyToClipboardTableCell
                textToCopy={task.started}
                text={<DateDistance from={task.started} />}
              />
            ) : (
              <TableCell>
                <em>n/a</em>
              </TableCell>
            )}
            {task.resolved ? (
              <CopyToClipboardTableCell
                textToCopy={task.resolved}
                text={<DateDistance from={task.resolved} />}
              />
            ) : (
              <TableCell>
                <em>n/a</em>
              </TableCell>
            )}
          </TableRow>
        )}
        headers={headers}
        sort={sort}
        onSortChange={this.handleSortChange}
      />
    );
  }
}
