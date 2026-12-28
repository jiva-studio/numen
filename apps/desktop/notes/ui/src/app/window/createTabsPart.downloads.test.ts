/**
 * What the tab of a failed download says, from the answer of the core to the text in the tab.
 */
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import {
  createCoreTransport,
  createLostConnection,
  type CoreAnswers,
} from '@numen/core-client/testing'
import { createDownloadApi } from '@/entities/file'
import { createDownloadTabs, createFileOpeners, DownloadPane } from '@/entities/tab'
import { createVaultClients } from '@/shared/api/clients'
import { createTestTabs } from '@/testing/tabs'

type FetchFile = NonNullable<NonNullable<CoreAnswers['files']>['fetchFile']>

const ERROR_CODE_UNAVAILABLE = 17
/** A code this window has no text for. */
const ERROR_CODE_OF_A_LATER_CORE = 9999

const GENERIC_SENTENCE = 'The file could not be downloaded.'

const failWith =
  (error: number, detail = ''): FetchFile =>
  () => ({ error, detail })

const openAbsentFile = async (fetchFile: FetchFile): Promise<string> => {
  const { files } = createVaultClients(createCoreTransport({ files: { fetchFile } }))
  const windowTabs = createTestTabs()
  const downloads = createDownloadTabs(DownloadPane, windowTabs, () => undefined)
  windowTabs.kinds.registerKind(downloads.kind)
  const openers = createFileOpeners({
    readFileKinds: async () => new Map(),
    isFileAbsent: async () => true,
    fetchFile: createDownloadApi(files).fetchFile,
    downloadTabs: downloads.tabs,
  })

  await openers.openFile('Videos/Lecture.mp4')

  const [tab] = windowTabs.handle.listTabs('download')
  return mount(DownloadPane, { props: { state: tab!.state as never } }).text()
}

describe('the tab of a failed download', () => {
  it.each(['internal error', 'request timed out'])(
    'states the reason of the core when the reason is "%s"',
    async (detail) => {
      const text = await openAbsentFile(failWith(ERROR_CODE_UNAVAILABLE, detail))

      expect(text).toContain(detail)
      expect(text).not.toContain(GENERIC_SENTENCE)
    },
  )

  it('states the generic sentence when the connection to the core is lost', async () => {
    const text = await openAbsentFile(() => {
      throw createLostConnection('socket closed')
    })

    expect(text).toContain(GENERIC_SENTENCE)
  })

  it('states the generic sentence when the core gives an unknown code without a reason', async () => {
    const text = await openAbsentFile(failWith(ERROR_CODE_OF_A_LATER_CORE))

    expect(text).toContain(GENERIC_SENTENCE)
  })
})
