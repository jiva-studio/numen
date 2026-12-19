export type SubscriptionPhase = 'none' | 'active' | 'grace' | 'readOnly' | 'deleted'

/** Whether the server takes the changes of the account in the phase: while the subscription runs and through its grace. */
export const canSendChanges = (phase: SubscriptionPhase | ''): boolean =>
  phase === 'active' || phase === 'grace'
