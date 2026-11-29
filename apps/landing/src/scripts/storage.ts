/** Keeps a value under a key; false where the storage is closed. */
export function writeStorageValue(key: string, value: string): boolean {
  try {
    localStorage.setItem(key, value)
    return true
  } catch {
    return false
  }
}
