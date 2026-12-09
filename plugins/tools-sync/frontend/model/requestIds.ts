/**
 * The request id of each action of the person on the subscription. An action that fails keeps its id, so the person
 * who tries it again sends the same request and the server, which may have done it before the answer was lost, does
 * it once. An action that succeeds is ended and lets its id go.
 */
export function createRequestIds(createId: () => string = () => crypto.randomUUID()) {
  const pending = new Map<string, string>()

  return {
    getRequestId(action: string): string {
      const requestId = pending.get(action) ?? createId()
      pending.set(action, requestId)
      return requestId
    },
    endAction(action: string): void {
      pending.delete(action)
    },
  }
}
