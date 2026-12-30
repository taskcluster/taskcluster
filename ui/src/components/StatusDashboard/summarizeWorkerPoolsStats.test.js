import summarizeWorkerPoolStats from './summarizeWorkerPoolsStats';

describe('summarizeWorkerPoolStats ', () => {
  it('should return empty values', () => {
    const out = summarizeWorkerPoolStats({ data: {} });

    expect(out.length).toEqual(4);
    expect(out[0].value).toEqual('0');
    expect(out[1].value).toEqual([]);
    expect(out[2].value).toEqual('0');
    expect(out[3].value).toEqual([]);
  });
  it('Should populate values', () => {
    const out = summarizeWorkerPoolStats({
      data: {
        workerPoolId: '',
        totals: {
          total: 10,
          daily: {
            '2021-01-01': 1,
            '2021-01-02': 2,
            '2021-01-03': 3,
            '2021-01-04': 4,
            '2021-01-05': 5,
            '2021-01-06': 6,
            '2021-01-07': 7,
          },
          hourly: {
            '2021-01-07T00:00:00.000Z': 1,
            '2021-01-07T01:00:00.000Z': 2,
            '2021-01-07T02:00:00.000Z': 3,
            '2021-01-07T03:00:00.000Z': 4,
            '2021-01-07T04:00:00.000Z': 5,
          },
        },
      },
    });

    expect(out.length).toEqual(4);
    expect(out[0].value).toEqual('10');
    expect(out[1].value).toEqual([1, 2, 3, 4, 5, 6, 7]);
    expect(out[2].value).toEqual('15');
    expect(out[3].value).toEqual([1, 2, 3, 4, 5]);
  });
  it('Should label a custom range', () => {
    const out = summarizeWorkerPoolStats({ data: {} }, undefined, true);

    expect(out[0].title).toEqual('Total errors (range)');
    expect(out[1].title).toEqual('Selected range (daily)');
    expect(out[2].title).toEqual('Total errors (hourly range)');
    expect(out[3].title).toEqual('Selected range (hourly)');
  });
  it('Should mark hourly omitted for a custom range without hourly buckets', () => {
    const out = summarizeWorkerPoolStats(
      { data: { totals: { total: 5, daily: {}, hourly: {} } } },
      undefined,
      true
    );

    expect(out[2].value).toEqual('n/a');
    expect(out[3].title).toEqual('Selected range (hourly omitted)');
    expect(out[3].type).toBeUndefined();
    expect(out[3].value).toBe('n/a');
  });
  it('shows a single bucket as a count instead of a trend', () => {
    const totals = { daily: { day: 3 }, hourly: { hour: 0 } };
    const out = summarizeWorkerPoolStats({ data: { totals } }, undefined, true);

    expect(out[1].type).toBeUndefined();
    expect(out[1].value).toBe('3');
    expect(out[3].type).toBeUndefined();
    expect(out[3].value).toBe('0');
  });
  it('keeps gaps between dates and hours with errors', () => {
    const totals = {
      total: 3,
      daily: { '2026-01-03': 2, '2026-01-01': 1 },
      hourly: { '2026-01-01T00:00:00Z': 1, '2026-01-01T03:00:00Z': 2 },
    };
    const out = summarizeWorkerPoolStats({ data: { totals } }, undefined, true);

    expect(out[1].value).toEqual([1, 0, 2]);
    expect(out[3].value).toEqual([1, 0, 0, 2]);
  });

  it('shows zero counts for an empty range', () => {
    const totals = { total: 0, daily: {}, hourly: {} };
    const out = summarizeWorkerPoolStats({ data: { totals } }, undefined, true);

    expect(out.map(item => item.value)).toEqual(['0', '0', '0', '0']);
  });
});
