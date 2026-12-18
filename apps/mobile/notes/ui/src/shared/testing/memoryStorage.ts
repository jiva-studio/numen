/** Preferences held in memory, with their items open to the test. */
export function createMemoryStorage(kept: Readonly<Record<string, string>> = {}) {
  const items = new Map(Object.entries(kept))
  return {
    items,
    getItem: (key: string): string | null => items.get(key) ?? null,
    setItem: (key: string, value: string): void => {
      items.set(key, value)
    },
  }
}
