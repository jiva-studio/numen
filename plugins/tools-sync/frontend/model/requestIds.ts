/**
 * The request id of each action of the person on the subscription. An action that fails keeps its id, so the person
 * who tries it again sends the same request and the server, which may have done it before the answer was lost, does
 * it once. An action that succeeds lets its id go.
 */
export function createRequestIds(createId: () => string = () => crypto.randomUUID()) {
  const pending = new Map<string, string>()

  return {
    async send<T>(action: string, call: (requestId: string) => Promise<T>): Promise<T> {
      const requestId = pending.get(action) ?? createId()
      pending.set(action, requestId)
      const result = await call(requestId)
      pending.delete(action)
      return result
    },
  }
}
