/**
 * The request id of the last action of the person on the subscription that has not succeeded. Trying that action
 * again sends the same id, so the server, which may have done it before the answer was lost, does it once. Another
 * action or a success drops the id: after the subscription has moved on, an outcome stored for an older action no
 * longer answers the person. One tracker serves the whole card: the plan changes, the release, the key link and the
 * purchase.
 */
export function createRequestIds(createId: () => string = () => crypto.randomUUID()) {
  let pending: { action: string; requestId: string } | undefined

  return {
    getRequestId(action: string): string {
      if (pending?.action !== action) pending = { action, requestId: createId() }
      return pending.requestId
    },
    endAction(): void {
      pending = undefined
    },
  }
}

export type RequestIds = ReturnType<typeof createRequestIds>
