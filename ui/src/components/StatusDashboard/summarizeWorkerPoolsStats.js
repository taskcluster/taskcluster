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
    customRange && !!stats?.hourly && Object.keys(stats.hourly).length === 0;

  const dailyLabel = customRange ? 'Selected range (daily)' : 'Last 7 days';
  const hourlyLabel = hourlyOmitted
    ? 'Selected range (hourly omitted)'
    : customRange
      ? 'Selected range (hourly)'
      : 'Last 24 hours';
  const totalHint =
    'Only retained errors are included. Older errors may have expired.';

  const trend = buckets => {
    const values = loading ? [] : Object.values(buckets || {});

    if (customRange && !loading && values.length < 2) {
      return { value: values.length ? format(values[0]) : 'n/a' };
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
      ...trend(stats?.daily),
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
      ...trend(stats?.hourly),
      link,
      error: error?.message,
      loading,
    },
  ];
};
