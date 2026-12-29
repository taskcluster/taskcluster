import React, { Component, Fragment } from 'react';
import { WorkerManager } from '@taskcluster/client-web';
import { Typography, Box, Button } from '@mui/material';
import Spinner from '../../../components/Spinner';
import Dashboard from '../../../components/Dashboard';
import ErrorPanel from '../../../components/ErrorPanel';
import { VIEW_WORKER_POOL_ERRORS_PAGE_SIZE } from '../../../utils/constants';
import WorkerManagerErrorsTable from '../../../components/WMErrorsTable';
import Search from '../../../components/Search';
import WorkerManagerErrorsSummary from '../../../components/WMErrorsSummary';
import Breadcrumbs from '../../../components/Breadcrumbs';
import Link from '../../../utils/Link';
import WorkersNavbar from '../../../components/WorkersNavbar';
import DatePicker from '../../../components/DatePicker';
import withPaginatedResource from '../../../hocs/withPaginatedResource';
import { withTaskclusterClient } from '../../../utils/TaskclusterClient';

const getLaunchConfigIdFromQuery = location => {
  const searchParams = new URLSearchParams(location.search ?? '');

  return decodeURIComponent(searchParams.get('launchConfigId') ?? '');
};

@withTaskclusterClient
@withPaginatedResource({
  fetch:
    props =>
    ({ workerPoolId, ...options }) => {
      const client = props.createTaskclusterClient({ Class: WorkerManager });

      return client.listWorkerPoolErrors(workerPoolId, options);
    },
  // Everything the request depends on lives here -- the hook refetches from
  // the first page whenever this payload changes, so a new pool or a new
  // launch config filter reloads the table.
  payload: props => {
    const launchConfigId = getLaunchConfigIdFromQuery(props.location);

    return {
      workerPoolId: decodeURIComponent(props.match.params.workerPoolId),
      limit: VIEW_WORKER_POOL_ERRORS_PAGE_SIZE,
      ...(launchConfigId ? { launchConfigId } : null),
    };
  },
  select: ({ workerPoolErrors }) => workerPoolErrors ?? [],
})
export default class WMViewErrors extends Component {
  state = {
    search: '',
    stats: null,
    statsLoading: true,
    statsError: null,
    from: null,
    to: null,
  };

  // Guards against out-of-order responses when the range changes.
  statsRequestId = 0;

  componentDidMount() {
    this.loadErrorStats();
  }

  componentWillUnmount() {
    this.statsRequestId++;
  }

  componentDidUpdate(prevProps) {
    if (
      prevProps.match.params.workerPoolId !==
      this.props.match.params.workerPoolId
    ) {
      this.loadErrorStats();
    }
  }

  get workerManagerClient() {
    return this.props.createTaskclusterClient({ Class: WorkerManager });
  }

  loadErrorStats = async () => {
    const requestId = ++this.statsRequestId;
    const workerPoolId = decodeURIComponent(
      this.props.match.params.workerPoolId
    );
    const { from, to } = this.state;

    this.setState({ stats: null, statsLoading: true, statsError: null });

    try {
      const stats = await this.workerManagerClient.workerPoolErrorStats({
        workerPoolId,
        ...(from ? { from } : {}),
        ...(to ? { to } : {}),
      });

      if (requestId !== this.statsRequestId) {
        return;
      }

      this.setState({ stats, statsLoading: false, statsError: null });
    } catch (statsError) {
      if (requestId !== this.statsRequestId) {
        return;
      }

      this.setState({ statsLoading: false, statsError });
    }
  };

  handleSearchSubmit = search => {
    this.setState({ search });
  };

  handleFromChange = date => {
    const from = date ? date.toISOString() : null;

    this.setState({ from }, this.loadErrorStats);
  };

  handleToChange = date => {
    const to = date ? date.toISOString() : null;

    this.setState({ to }, this.loadErrorStats);
  };

  handleClearRange = () => {
    this.setState({ from: null, to: null }, this.loadErrorStats);
  };

  handleStatClick = launchConfigId => {
    if (!launchConfigId || launchConfigId === 'unknown') {
      return;
    }

    const {
      match: {
        params: { workerPoolId },
      },
    } = this.props;

    // only launch config id is handled currently
    this.props.history.push(
      `/worker-manager/${encodeURIComponent(
        workerPoolId
      )}/launch-configs?launchConfigId=${encodeURIComponent(
        launchConfigId
      )}&includeArchived=true`
    );
  };

  render() {
    const { search, stats, statsLoading, statsError, from, to } = this.state;
    const {
      loading,
      error,
      items,
      page,
      hasNextPage,
      hasPreviousPage,
      nextPage,
      previousPage,
      match: {
        params: { workerPoolId },
      },
      location,
    } = this.props;
    const launchConfigId = getLaunchConfigIdFromQuery(location);
    const initialLoad = loading && !items.length;
    let title = `Errors for "${decodeURIComponent(workerPoolId)}"`;

    if (launchConfigId) {
      title += ` and LaunchConfigId "${decodeURIComponent(launchConfigId)}"`;
    }

    const hasCustomRange = !!(from || to);

    return (
      <Dashboard
        title={title}
        disableTitleFormatting
        search={
          <Search
            disabled={loading}
            onSubmit={this.handleSearchSubmit}
            placeholder="Title, description, or error ID"
          />
        }>
        <ErrorPanel fixed error={error || statsError} />

        <div style={{ flexGrow: 1, marginRight: 8 }}>
          <Breadcrumbs>
            <Link to="/worker-manager">
              <Typography variant="body2">Worker Manager</Typography>
            </Link>
            <Link to={`/worker-manager/${workerPoolId}`}>
              <Typography variant="body2">
                {decodeURIComponent(workerPoolId)}
              </Typography>
            </Link>

            <WorkersNavbar
              workerPoolId={decodeURIComponent(workerPoolId)}
              hasWorkerPool
            />
          </Breadcrumbs>
        </div>

        <Box
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 2,
            marginBottom: 2,
            flexWrap: 'wrap',
          }}>
          <DatePicker
            label="From"
            value={from ? new Date(from) : null}
            onChange={this.handleFromChange}
          />
          <DatePicker
            label="To"
            value={to ? new Date(to) : null}
            onChange={this.handleToChange}
          />
          {hasCustomRange && (
            <Button
              variant="outlined"
              size="small"
              onClick={this.handleClearRange}>
              Clear range
            </Button>
          )}
        </Box>

        {initialLoad && <Spinner loading />}

        {!initialLoad && stats && (
          <WorkerManagerErrorsSummary
            stats={stats}
            loading={statsLoading}
            selectedLaunchConfigId={launchConfigId}
            onStatClick={this.handleStatClick}
            includeLaunchConfig
            customRange={hasCustomRange}
          />
        )}

        {!error && !initialLoad && (
          <Fragment>
            {launchConfigId && (
              <Box
                sx={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                }}>
                <Typography variant="subtitle1" style={{ padding: 12 }}>
                  Showing errors for Launch Config ID: &quot;
                  {decodeURIComponent(launchConfigId)}&quot;
                </Typography>
                <Button
                  variant="outlined"
                  component={Link}
                  to={`/worker-manager/${encodeURIComponent(
                    workerPoolId
                  )}/errors`}
                  style={{ marginLeft: 8 }}>
                  Show all errors
                </Button>
              </Box>
            )}
            <WorkerManagerErrorsTable
              searchTerm={search}
              workerPoolId={workerPoolId}
              items={items}
              page={page}
              loading={loading}
              hasNextPage={hasNextPage}
              hasPreviousPage={hasPreviousPage}
              onNextPage={nextPage}
              onPreviousPage={previousPage}
            />
          </Fragment>
        )}
      </Dashboard>
    );
  }
}
