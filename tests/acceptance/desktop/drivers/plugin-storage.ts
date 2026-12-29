/** What the application keeps on disk for its plugins between two starts. */
import fs from 'node:fs'
import path from 'node:path'
import { getCacheFolder } from './platform.js'

/** The version and configuration of the plugins of the application before an update. */
const EARLIER_VERSION = 'earlier'

/** Makes everything kept for the plugins of an earlier version, as it is on the first start after an update. */
export function markStorageOutdated(state: string): void {
  const storage = path.join(getCacheFolder(state), 'plugin-storage')
  for (const folder of ['connections', 'models']) {
    for (const name of fs.readdirSync(path.join(storage, folder))) {
      const file = path.join(storage, folder, name)
      const kept: unknown = JSON.parse(fs.readFileSync(file, 'utf8'), (key, value: unknown) =>
        key === 'pluginVersion' || key === 'configRevision' ? EARLIER_VERSION : value,
      )
      fs.writeFileSync(file, JSON.stringify(kept))
    }
  }
  for (const plugin of fs.readdirSync(path.join(storage, 'plugins'))) {
    fs.writeFileSync(path.join(storage, 'plugins', plugin, '.plugin-version'), EARLIER_VERSION)
  }
}
