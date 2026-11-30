import React, { Component, Fragment } from 'react';
import { arrayOf, bool, func, object, string } from 'prop-types';
import { parse, stringify } from 'qs';
import { withRouter } from 'react-router-dom';
import { formatDistanceStrict, parseISO } from 'date-fns';
import withStyles from '../../utils/withStyles';
import { TableCell, TableRow, Typography } from '@mui/material';
import LinkIcon from 'mdi-react/LinkIcon';
import DeleteIcon from 'mdi-react/DeleteIcon';
import Button from '../Button';
import CopyToClipboardTableCell from '../CopyToClipboardTableCell';
import StatusLabel from '../StatusLabel';
import DateDistance from '../DateDistance';
import TableCellItem from '../TableCellItem';
import PaginatedDataTable from '../PaginatedDataTable';
import Label from '../Label';
import DialogAction from '../DialogAction';
import { NULL_PROVIDER, VIEW_WORKERS_PAGE_SIZE } from '../../utils/constants';
import { pagination } from '../../utils/prop-types';
import { withAuth } from '../../utils/Auth';
import Link from '../../utils/Link';
import { removeWorker } from '../../utils/client';
import { enableTerminate, terminateDisabled } from '../../utils/terminate';

const headers = [
  { id: 'Worker Group', label: 'Worker Group', sortValue: w => w.workerGroup },
  { id: 'Worker ID', label: 'Worker ID', sortValue: w => w.workerId },
  { id: 'Worker State', label: 'Worker State', sortValue: w => w.state },
  {
    id: 'Worker Capacity',
    label: 'Worker Capacity',
    sortValue: w => w.capacity,
  },
  { id: 'Last Active', label: 'Last Active', sortValue: w => w.lastDateActive },
  { id: 'First Claim', label: 'First Claim', sortValue: w => w.firstClaim },
  {
    id: 'Most Recent Task',
    label: 'Most Recent Task',
    sortValue: w => w.latestTask?.run?.taskId,
  },
  {
    id: 'Task State',
    label: 'Task State',
    sortValue: w => w.latestTask?.run?.state,
  },
  {
    id: 'Task Started',
    label: 'Task Started',
    sortValue: w => w.latestTask?.run?.started,
  },
  {
    id: 'Task Resolved',
    label: 'Task Resolved',
    sortValue: w => w.latestTask?.run?.resolved,
  },
  {
    id: 'Quarantined',
    label: 'Quarantined',
    sortValue: w => w.quarantineUntil,
  },
  { id: 'actions', label: '', sortValue: null },
];

const iconSize = 16;

@withAuth
@withRouter
@withStyles(theme => ({
  linksIcon: {
    marginLeft: theme.spacing(1),
  },
  button: {
    marginLeft: theme.spacing(-2),
    marginRight: theme.spacing(1),
    borderRadius: 4,
  },
}))
/**
 * Display relevant information about workers in a table.
 */
export default class WorkersTable extends Component {
  static propTypes = {
    /** One page of workers from the worker-manager REST API. */
    workers: arrayOf(object).isRequired,
    loading: bool,
    /** Worker type name */
    workerType: string.isRequired,
    /** Provisioner identifier */
    provisionerId: string.isRequired,
    getCredentials: func,
    ...pagination,
  };

  static defaultProps = {
    loading: false,
    hasNextPage: false,
    hasPreviousPage: false,
  };

  state = {
    error: null,
    open: false,
    title: '',
    body: '',
    confirmText: '',
    workerPoolId: '',
    workerGroup: '',
    workerId: '',
  };

  handleDialogActionOpen = (workerPoolId, workerGroup, workerId) => () => {
    this.setState({
      open: true,
      title: 'Terminate Worker?',
      body: `This will terminate the worker with id ${workerId} in group ${workerGroup} within worker pool ${workerPoolId}.`,
      confirmText: 'Terminate Worker',
      workerPoolId,
      workerGroup,
      workerId,
    });
  };

  handleDeleteClick = async () => {
    const { workerPoolId, workerGroup, workerId } = this.state;
    const { getCredentials } = this.props;

    this.setState({
      error: null,
    });

    try {
      await removeWorker({
        workerPoolId,
        workerGroup,
        workerId,
        getCredentials,
      });
      this.setState({
        open: false,
      });
    } catch (error) {
      this.handleDialogActionError(error);
    }
  };

  handleDialogActionError = error => {
    this.setState({
      error,
    });
  };

  handleDialogActionClose = () => {
    this.setState({
      error: null,
      open: false,
    });
  };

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
        { sortBy: 'Last Active', sortDirection: 'desc', ...query },
        { addQueryPrefix: true }
      ),
    });
  }

  render() {
    const query = parse(this.props.location.search.slice(1));
    const sort = query.sortBy
      ? { id: query.sortBy, direction: query.sortDirection }
      : { id: 'Last Active', direction: 'desc' };
    const {
      provisionerId,
      workerType,
      workers,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
      classes,
    } = this.props;
    const { open, error, title, confirmText, body } = this.state;

    return (
      <Fragment>
        <PaginatedDataTable
          items={workers}
          pageSize={VIEW_WORKERS_PAGE_SIZE}
          page={page}
          loading={loading}
          hasNextPage={hasNextPage}
          hasPreviousPage={hasPreviousPage}
          onNextPage={onNextPage}
          onPreviousPage={onPreviousPage}
          headers={headers}
          sort={sort}
          onSortChange={this.handleSortChange}
          renderRow={worker => {
            const {
              workerId,
              workerGroup,
              latestTask,
              firstClaim,
              quarantineUntil,
              lastDateActive,
              state,
              capacity,
              providerId,
              workerPoolId,
            } = worker;

            return (
              <TableRow key={`${workerGroup}/${workerId}`}>
                <TableCell>{workerGroup}</TableCell>
                <TableCell>
                  <Link
                    to={`/provisioners/${provisionerId}/worker-types/${workerType}/workers/${workerGroup}/${workerId}`}>
                    <TableCellItem button>
                      {workerId}
                      <LinkIcon className={classes.linksIcon} size={iconSize} />
                    </TableCellItem>
                  </Link>
                </TableCell>
                <TableCell>
                  {state ? (
                    <StatusLabel state={state.toUpperCase()} />
                  ) : (
                    <em>n/a</em>
                  )}
                </TableCell>
                <TableCell> {capacity || 0} </TableCell>
                {lastDateActive ? (
                  <CopyToClipboardTableCell
                    textToCopy={lastDateActive}
                    text={<DateDistance from={lastDateActive} />}
                  />
                ) : (
                  <TableCell>
                    <em>n/a</em>
                  </TableCell>
                )}
                <CopyToClipboardTableCell
                  textToCopy={firstClaim}
                  text={<DateDistance from={firstClaim} />}
                />
                <TableCell>
                  {latestTask?.run ? (
                    <Link
                      to={`/tasks/${latestTask.run.taskId}/runs/${latestTask.run.runId}`}>
                      <TableCellItem button>
                        {latestTask.run.taskId}
                        <LinkIcon
                          className={classes.linksIcon}
                          size={iconSize}
                        />
                      </TableCellItem>
                    </Link>
                  ) : (
                    <em>n/a</em>
                  )}
                </TableCell>
                <TableCell>
                  {latestTask?.run?.state ? (
                    <StatusLabel state={latestTask.run.state} />
                  ) : (
                    <em>n/a</em>
                  )}
                </TableCell>
                {latestTask?.run?.started ? (
                  <CopyToClipboardTableCell
                    textToCopy={latestTask.run.started}
                    text={<DateDistance from={latestTask.run.started} />}
                  />
                ) : (
                  <TableCell>n/a</TableCell>
                )}
                {latestTask?.run?.resolved ? (
                  <CopyToClipboardTableCell
                    textToCopy={latestTask.run.resolved}
                    text={<DateDistance from={latestTask.run.resolved} />}
                  />
                ) : (
                  <TableCell>n/a</TableCell>
                )}
                <TableCell>
                  {quarantineUntil &&
                  parseISO(quarantineUntil).getTime() > Date.now() ? (
                    formatDistanceStrict(
                      new Date(),
                      parseISO(quarantineUntil),
                      {
                        unit: 'day',
                      }
                    )
                  ) : (
                    <em>n/a</em>
                  )}
                </TableCell>
                <TableCell>
                  {providerId !== NULL_PROVIDER && enableTerminate(state) && (
                    <Button
                      requiresAuth
                      disabled={terminateDisabled(state, providerId)}
                      variant="outlined"
                      endIcon={<DeleteIcon size={iconSize} />}
                      onClick={this.handleDialogActionOpen(
                        workerPoolId,
                        workerGroup,
                        workerId
                      )}
                      tooltipProps={{ title: 'Terminate Worker' }}>
                      Terminate
                    </Button>
                  )}
                  {state === 'stopping' && (
                    <Label status="warning" className={classes.button}>
                      Scheduled for termination
                    </Label>
                  )}
                </TableCell>
              </TableRow>
            );
          }}
        />
        {open && (
          <DialogAction
            open={open}
            onSubmit={this.handleDeleteClick}
            onClose={this.handleDialogActionClose}
            onError={this.handleDialogActionError}
            error={error}
            title={title}
            body={<Typography>{body}</Typography>}
            confirmText={confirmText}
          />
        )}
      </Fragment>
    );
  }
}
