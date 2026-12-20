import { getReaderKindId } from '@numen/plugin-host'

/** A plugin as the settings list it: the id and the file extensions of each of its readers. */
interface ListedPlugin {
  readonly readers?: readonly { readonly id: string; readonly extensions: readonly string[] }[]
}

/**
 * The file extensions the readers of a tab kind open, as the plugins list them, so a window knows
 * what a reader shows before its plugin starts there. None for a kind that no listed reader has.
 */
export const findReaderExtensions = (
  plugins: readonly ListedPlugin[],
  kind: string,
): readonly string[] =>
  plugins.flatMap((plugin) =>
    (plugin.readers ?? [])
      .filter((reader) => getReaderKindId(reader.id) === kind)
      .flatMap((reader) => reader.extensions),
  )
