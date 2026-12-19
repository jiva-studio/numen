/** A random whole number from 0 up to below `limit`, drawn without bias from the random source of the browser. */
export function drawBelow(limit: number): number {
  const range = 0x100000000
  const largest = range - (range % limit)
  const buffer = new Uint32Array(1)
  let value: number
  do {
    crypto.getRandomValues(buffer)
    value = buffer[0]
  } while (value >= largest)
  return value % limit
}
