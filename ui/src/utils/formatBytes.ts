const UNITS = ['B', 'kB', 'MB', 'GB', 'TB', 'PB'];

export default function formatBytes(bytes: number): string {
  if (bytes === 0) {
    return '0 B';
  }

  let exponent = Math.min(Math.floor(Math.log10(bytes) / 3), UNITS.length - 1);

  if (
    exponent < UNITS.length - 1 &&
    Math.round(bytes / 1000 ** exponent) >= 1000
  ) {
    exponent += 1;
  }

  const value = bytes / 1000 ** exponent;
  const formatted =
    exponent === 0 || value >= 100
      ? value.toFixed(0)
      : value.toFixed(1).replace(/\.0$/, '');

  return `${formatted} ${UNITS[exponent]}`;
}
