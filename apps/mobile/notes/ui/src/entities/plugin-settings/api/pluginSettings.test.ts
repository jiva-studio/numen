/** The settings of the plugins against the settings calls of the core, whose answers carry the version of their state. */
import { describe, expect, it } from 'vitest'
import { createSettingsRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createPluginSettingsApi } from './pluginSettings'

const SYNC = 'org.example.sync'

function createSettingsCore() {
  const core = { interval: 60, version: 1n, reads: 0 }
  const waiting: (() => void)[] = []
  let isHeld = false
  const transport = createCoreTransport({
    settingsService: {
      getSettings: async () => {
        core.reads += 1
        const answer = {
          version: core.version,
          plugins: [
            {
              id: SYNC,
              name: 'Sync',
              settings: [
                {
                  key: 'interval',
                  type: 'number',
                  title: 'Interval',
                  valueJson: String(core.interval),
                },
              ],
            },
          ],
        }
        if (isHeld) await new Promise<void>((resolve) => waiting.push(resolve))
        return answer
      },
      writeSettings: (request) => {
        core.interval = Number(request.settings[0]?.value)
        core.version += 1n
        return { version: core.version }
      },
    },
  })
  return Object.assign(core, {
    api: createPluginSettingsApi({ settings: createSettingsRpc(transport) }),
    hold: () => {
      isHeld = true
    },
    release: () => {
      isHeld = false
      for (const give of waiting.splice(0)) give()
    },
    countWaiting: () => waiting.length,
  })
}

describe('createPluginSettingsApi', () => {
  it('reads the settings again when the answer is older than a write that finished meanwhile', async () => {
    const core = createSettingsCore()
    core.hold()
    const reading = core.api.read()
    await expect.poll(core.countWaiting).toBe(1)

    await core.api.write(`${SYNC}/interval`, 300)
    core.release()

    const read = await reading
    expect(read.ok && read.value[0]?.settings[0]?.value).toBe(300)
    expect(core.reads).toBe(2)
  })

  it('takes a value changed elsewhere after its own write', async () => {
    const core = createSettingsCore()
    await core.api.write(`${SYNC}/interval`, 300)
    Object.assign(core, { interval: 900, version: core.version + 1n })

    const read = await core.api.read()

    expect(read.ok && read.value[0]?.settings[0]?.value).toBe(900)
    expect(core.reads).toBe(1)
  })
})
