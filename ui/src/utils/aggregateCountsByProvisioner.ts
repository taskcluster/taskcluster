import splitTaskQueueId from './splitTaskQueueId';

export interface TaskQueueCounts {
  taskQueueId: string;
  pendingTasks: number;
  claimedTasks: number;
}

export interface ProvisionerCounts {
  pendingTasks: number;
  claimedTasks: number;
  workerTypeCount: number;
}

export default function aggregateCountsByProvisioner(
  taskQueues: TaskQueueCounts[]
) {
  const byProvisioner: Record<string, ProvisionerCounts> = {};

  taskQueues.forEach(({ taskQueueId, pendingTasks, claimedTasks }) => {
    const { provisionerId } = splitTaskQueueId(taskQueueId);
    const totals = byProvisioner[provisionerId] ?? {
      pendingTasks: 0,
      claimedTasks: 0,
      workerTypeCount: 0,
    };

    byProvisioner[provisionerId] = totals;
    totals.pendingTasks += pendingTasks;
    totals.claimedTasks += claimedTasks;
    totals.workerTypeCount += 1;
  });

  return byProvisioner;
}
