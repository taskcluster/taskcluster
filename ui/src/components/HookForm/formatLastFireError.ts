/**
 * Format a hook last fire error, which the hooks service returns as
 * stringified JSON or a plain string
 */
export default function formatLastFireError(error: string): string {
  try {
    const { message, body } = JSON.parse(error);
    const parts = [
      body?.code && `API Error: ${body.code}`,
      body?.message ?? message,
    ].filter(Boolean);

    if (parts.length) {
      return parts.join('\n\n');
    }
  } catch {
    // not JSON
  }

  return error;
}
