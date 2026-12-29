import React, { Component } from 'react';
import { WorkerManager } from '@taskcluster/client-web';
import { TableRow, TableCell, Typography } from '@mui/material';
import MessageAlertIcon from 'mdi-react/MessageAlertIcon';
import LinkIcon from 'mdi-react/LinkIcon';
import Spinner from '../../../components/Spinner';
import Dashboard from '../../../components/Dashboard';
import ErrorPanel from '../../../components/ErrorPanel';
import WorkerManagerErrorsSummary from '../../../components/WMErrorsSummary';
import DataTable from '../../../components/DataTable';
import Link from '../../../utils/Link';
import TableCellItem from '../../../components/TableCellItem';
import Breadcrumbs from '../../../components/Breadcrumbs';
import SummaryHeader from '../../../components/WMErrorsSummary/SummaryHeader';
import { withTaskclusterClient } from '../../../utils/TaskclusterClient';

@withTaskclusterClient
export default class WMViewErrorCenter extends Component {
  state = {
    loading: true,
    error: null,
    stats: null,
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

  get workerManagerClient() {
    return this.props.createTaskclusterClient({ Class: WorkerManager });
  }

  loadErrorStats = async () => {
    const requestId = ++this.statsRequestId;
    const { from, to } = this.state;

    this.setState({ loading: true });

    try {
      // No workerPoolId: one request covering every pool, keyed by pool id.
      const stats =
        from || to
          ? await this.workerManagerClient.workerPoolErrorStats({
              ...(from ? { from } : {}),
              ...(to ? { to } : {}),
            })
          : await this.workerManagerClient.workerPoolErrorStats();

      if (requestId !== this.statsRequestId) {
        return;
      }

      this.setState({ stats, loading: false, error: null });
    } catch (error) {
      if (requestId !== this.statsRequestId) {
        return;
      }

      this.setState({ loading: false, error });
    }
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

  render() {
    const { loading, error, stats, from, to } = this.state;
    const hasCustomRange = !!(from || to);
    const items =
      !loading && !error
        ? Object.entries(stats?.totals?.workerPool ?? {}).map(
            ([key, value]) => ({ workerPool: key, errorsCount: value })
          )
        : [];
    const headers = [
      { label: 'Errors by Worker Pool', id: 'workerPool' },
      { label: 'Errors Count', id: 'errorsCount' },
    ];

    return (
      <Dashboard title="Worker Manager Errors Summary" disableTitleFormatting>
        <ErrorPanel fixed error={error} />

        <div style={{ flexGrow: 1, marginRight: 8 }}>
          <Breadcrumbs>
            <Link to="/worker-manager">
              <Typography variant="body2">Worker Manager</Typography>
            </Link>
            <Typography variant="body2" color="textSecondary">
              Provisioning errors
            </Typography>
          </Breadcrumbs>
        </div>

        <SummaryHeader
          from={from}
          to={to}
          onFromChange={this.handleFromChange}
          onToChange={this.handleToChange}
          onClear={this.handleClearRange}
        />

        {loading && <Spinner loading />}

        {!error && !loading && (
          <React.Fragment>
            <WorkerManagerErrorsSummary
              stats={stats}
              loading={loading}
              customRange={hasCustomRange}
            />

            <Typography variant="h6" gutterBottom>
              {`Errors by Worker Pool (${hasCustomRange ? 'selected range' : 'retained errors'})`}
            </Typography>

            <DataTable
              items={items}
              headers={headers}
              initialSort={{ id: 'errorsCount', direction: 'desc' }}
              renderRow={row => (
                <TableRow key={row.workerPool}>
                  <TableCell>
                    <TableCellItem
                      title="View Worker Pool"
                      to={`/worker-manager/${encodeURIComponent(
                        row.workerPool
                      )}`}>
                      {row.workerPool}
                      <LinkIcon />
                    </TableCellItem>
                  </TableCell>
                  <TableCell>
                    <TableCellItem
                      title="View errors"
                      to={`/worker-manager/${encodeURIComponent(
                        row.workerPool
                      )}/errors`}>
                      {row.errorsCount}
                      <MessageAlertIcon />
                    </TableCellItem>
                  </TableCell>
                </TableRow>
              )}
            />
          </React.Fragment>
        )}
      </Dashboard>
    );
  }
}
