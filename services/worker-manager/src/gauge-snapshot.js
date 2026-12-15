/**
 * Buffer gauge writes during an asynchronous pass and publish them together,
 * so series that were not written in this pass disappear.
 *
 * @param {import('@taskcluster/lib-monitor').Monitor} monitor
 * @param {string[]} names - metric ids owned by this pass
 */
export function gaugeSnapshot(monitor, names) {
  const samples = [];
  return {
    metric: new Proxy(monitor.metric, {
      get(target, name) {
        if (!names.includes(String(name))) {
          throw new Error(`Gauge "${String(name)}" is not part of this snapshot`);
        }
        const set = target[name];
        return (value, labels) => samples.push({ set, value, labels });
      },
    }),
    publish() {
      monitor.resetGauges({ names });
      for (const { set, value, labels } of samples) {
        set(value, labels);
      }
    },
  };
}
