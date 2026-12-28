import type { ConnectionInfo } from './types'

/** The longest title in a made name, in characters: the 64 of a name less the room of its number. */
const MAX_TITLE_LENGTH = 58

/** The title of a type as the name of a new connection, with a number where another connection has it. */
export const makeConnectionName = (
  title: string,
  connections: readonly Pick<ConnectionInfo, 'name'>[],
): string => {
  const base = [...title].slice(0, MAX_TITLE_LENGTH).join('').trim()
  const names = new Set(connections.map((one) => one.name.toLowerCase()))
  let name = base
  for (let number = 2; names.has(name.toLowerCase()); number++) name = `${base} ${number}`
  return name
}
