// Stryker disable StringLiteral: interface copy that code never compares
/** The words the task status writes. */
export const WORDS = {
  idle: 'Idle',
  of: 'of',
  failed: 'failed',
  noneRunning: 'No tasks running',
  tasksDone: 'tasks done',
  title: 'Background tasks',
  empty: 'No active background tasks',
  close: 'Close',
  cancel: 'Cancel task',
  cancelling: 'Cancelling',
  retry: 'Retry task',
  dismiss: 'Dismiss',
} as const
