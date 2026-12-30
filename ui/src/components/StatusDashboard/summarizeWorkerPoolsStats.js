import format from './format';

// `data` is a `workerManager.workerPoolErrorStats` response.
export default (
  wmStats,
  link = '/worker-manager/errors',
  customRange = false
) => {
  const { data, loading, error } = wmStats;
  const stats = data?.totals;
  let hourlyTotal = 0;

  if (stats?.hourly) {
    hourlyTotal = Object.values(stats.hourly).reduce(
      (acc, cur) => acc + cur,
      0
    );
  }

  const hourlyOmitted =
    customRange &&
    stats?.total > 0 &&
    !!stats?.hourly &&
    Object.keys(stats.hourly).length === 0;

  const dailyLabel = customRange ? 'Selected range (daily)' : 'Last 7 days';
  const hourlyLabel = hourlyOmitted
    ? 'Selected range (hourly omitted)'
    : customRange
      ? 'Selected range (hourly)'
      : 'Last 24 hours';
  const totalHint =
    'Only retained errors are included. Older errors may have expired.';

  const trend = (buckets = {}, interval) => {
    if (loading || !customRange) {
      return { type: 'graph', value: loading ? [] : Object.values(buckets) };
    }

    const dates = Object.keys(buckets).sort();

    if (!dates.length) {
      return { value: stats?.total ? 'n/a' : '0' };
    }
    if (dates.length === 1) {
      return { value: format(buckets[dates[0]]) };
    }

    // The API skips empty buckets. Preserve gaps between points on the graph.
    const start = Date.parse(dates[0]);
    const end = Date.parse(dates.at(-1));
    const values = Array((end - start) / interval + 1).fill(0);

    for (const date of dates) {
      values[(Date.parse(date) - start) / interval] = buckets[date];
    }

    return { type: 'graph', value: values };
  };

  return [
    {
      title: customRange ? 'Total errors (range)' : 'Total errors 7d',
      hint: totalHint,
      value: loading ? '...' : format(stats?.total || 0),
      link,
      error: error?.message,
      loading,
    },
    {
      title: dailyLabel,
      ...trend(stats?.daily, 24 * 60 * 60 * 1000),
      link,
      error: error?.message,
      loading,
    },
    {
      title: customRange ? 'Total errors (hourly range)' : 'Total errors 24h',
      value: loading ? '...' : hourlyOmitted ? 'n/a' : format(hourlyTotal),
      link,
      error: error?.message,
      loading,
    },
    {
      title: hourlyLabel,
      ...trend(stats?.hourly, 60 * 60 * 1000),
      link,
      error: error?.message,
      loading,
    },
  ];
};
