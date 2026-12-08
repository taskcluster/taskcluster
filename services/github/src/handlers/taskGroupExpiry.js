/**
 * Keep a build's expiration in step with its Queue task group, so the
 * expireBuilds cron removes it once the task group has expired.
 * This receives every task group, for all schedulers
 * For groups that aren't github builds it updates nothing
 **/
export async function taskGroupExpiryHandler(message) {
  const { taskGroupId, expires } = message.payload;
  await this.context.db.fns.set_github_build_expires(taskGroupId, new Date(expires));
}
