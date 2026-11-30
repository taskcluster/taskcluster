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
import { withTaskclusterClient } from '../../../utils/TaskclusterClient';

@withTaskclusterClient
export default class WMViewErrorCenter extends Component {
  state = {
    loading: true,
    error: null,
    stats: null,
  };

  componentDidMount() {
    this.loadErrorStats();
  }

  get workerManagerClient() {
    return this.props.createTaskclusterClient({ Class: WorkerManager });
  }

  loadErrorStats = async () => {
    this.setState({ loading: true });

    try {
      // No workerPoolId: one request covering every pool, keyed by pool id.
      const stats = await this.workerManagerClient.workerPoolErrorStats();

      this.setState({ stats, loading: false, error: null });
    } catch (error) {
      this.setState({ loading: false, error });
    }
  };

  render() {
    const { loading, error, stats } = this.state;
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

        {loading && <Spinner loading />}

        {!error && !loading && (
          <React.Fragment>
            <WorkerManagerErrorsSummary stats={stats} loading={loading} />

            <Typography variant="h6" gutterBottom>
              Errors by Worker Pool (last 7 days)
            </Typography>

            <DataTable
              items={items}
              headers={headers}
              initialSort={{ id: 'errorsCount', direction: 'desc' }}
              renderRow={row => (
                <TableRow key={row.workerPool}>
                  <TableCell>
                    <Link
                      title="View Worker Pool"
                      to={`/worker-manager/${encodeURIComponent(
                        row.workerPool
                      )}`}>
                      <TableCellItem button>
                        {row.workerPool}
                        <LinkIcon />
                      </TableCellItem>
                    </Link>
                  </TableCell>
                  <TableCell>
                    <Link
                      title="View errors"
                      to={`/worker-manager/${encodeURIComponent(
                        row.workerPool
                      )}/errors`}>
                      <TableCellItem button>
                        {row.errorsCount}
                        <MessageAlertIcon />
                      </TableCellItem>
                    </Link>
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
