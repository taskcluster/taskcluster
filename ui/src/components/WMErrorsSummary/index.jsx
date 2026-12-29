import React, { Component, Fragment } from 'react';
import { bool, func, object, string } from 'prop-types';
import { Grid } from '@mui/material';
import summarizeWorkerPoolsStats from '../StatusDashboard/summarizeWorkerPoolsStats';
import StatusGroup from '../StatusDashboard/StatusGroup';
import Button from '../Button';

const MiniTable = ({
  data,
  title,
  onStatClick,
  selectedKey,
  pageSize = 15,
}) => (
  <div>
    <table aria-label={title} style={{ width: '100%' }}>
      <thead>
        <tr>
          <th align="left">
            {title}
            {Object.keys(data).length > pageSize ? ` (top ${pageSize})` : ''}
          </th>
          <th align="left">Count</th>
        </tr>
      </thead>
      <tbody>
        {Object.entries(data)
          .sort((a, b) => b[1] - a[1])
          .slice(0, pageSize)
          .map(([key, value]) => (
            <tr
              key={key}
              style={{
                backgroundColor: selectedKey === key ? '#55555533' : '',
              }}
              sx={{ '&:last-child td, &:last-child th': { border: 0 } }}>
              <td>
                {onStatClick ? (
                  <Button
                    style={{ padding: 0 }}
                    onClick={() => onStatClick(key)}>
                    {key}
                  </Button>
                ) : (
                  key
                )}
              </td>
              <td>{value}</td>
            </tr>
          ))}
      </tbody>
    </table>
  </div>
);

export default class WorkerManagerErrorsSummary extends Component {
  static propTypes = {
    // a `workerManager.workerPoolErrorStats` response
    stats: object,
    loading: bool,
    onStatClick: func,
    selectedLaunchConfigId: string,
    includeLaunchConfig: bool,
    customRange: bool,
  };

  static defaultProps = {
    stats: null,
    loading: false,
  };

  render() {
    const { stats, loading, includeLaunchConfig, customRange } = this.props;
    const errorWidgets =
      !loading && stats
        ? {
            Summary: summarizeWorkerPoolsStats(
              { data: stats, loading },
              undefined,
              customRange
            ),
          }
        : {};

    return (
      <Fragment>
        {!loading && errorWidgets && (
          <Fragment>
            <StatusGroup widgets={errorWidgets} showTitle={false} tiny />
            <Grid container spacing={2} style={{ marginBottom: 28 }}>
              <Grid size={{ xs: 12, md: 4 }}>
                <MiniTable
                  data={stats?.totals?.title}
                  title="Errors by title"
                />
              </Grid>
              <Grid size={{ xs: 12, md: 4 }}>
                <MiniTable
                  data={stats?.totals?.code}
                  title="Errors by error code"
                />
              </Grid>
              {includeLaunchConfig && (
                <Grid size={{ xs: 12, md: 4 }}>
                  <MiniTable
                    data={stats?.totals?.launchConfig}
                    title="Errors by launch config"
                    selectedKey={this.props.selectedLaunchConfigId}
                    onStatClick={this.props.onStatClick}
                  />
                </Grid>
              )}
            </Grid>
          </Fragment>
        )}
      </Fragment>
    );
  }
}
