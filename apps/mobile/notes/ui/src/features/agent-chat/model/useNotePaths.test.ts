/** When the core is asked for the notes the replies link by identifier, over the real note client. */
import { describe, expect, it } from 'vitest'
import { computed, effectScope, ref, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import { createVaultFile, type VaultFile } from '@/entities/file'
import { createNoteApi } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import type { Chat } from '../lib/chat'
import { useNotePaths } from './useNotePaths'

const PEAS = 'note://01PEAS'
const BEANS = 'note://01BEANS'

function openReplies(saved: string) {
  const requests: string[] = []
  const noteFiles = new Map([
    [PEAS, 'Peas.md'],
    [BEANS, 'Beans.md'],
  ])
  const transport = createCoreTransport({
    notes: {
      resolveAddresses: ({ text }) => {
        requests.push(text)
        const addresses = text.split('\n').map((raw) => raw.slice(2, -2))
        return {
          links: addresses.map((address) => ({ raw: `[[${address}]]`, address, text: address })),
          resolvedAddresses: addresses.map((address) => ({
            address,
            path: noteFiles.get(address) ?? '',
          })),
        }
      },
    },
  })
  const chats = ref<readonly Chat[]>([
    { id: 'beds', title: 'Beds', when: '', turns: [{ isMine: false, text: saved }] },
  ])
  const live = shallowRef('')
  const files = shallowRef<readonly VaultFile[]>([createVaultFile('Peas.md', true, false)])
  const talk = {
    chats,
    answers: {
      live: computed(() => ({
        chatId: 'beds',
        run: 1,
        turn: { step: '', text: live.value, isRunning: true },
      })),
      stop: () => undefined,
    },
    card: computed(() => null),
  }
  const scope = effectScope()
  const paths = scope.run(() =>
    useNotePaths(createNoteApi(createMobileClients(transport).notes), talk, files),
  )
  const write = async (text: string): Promise<void> => {
    live.value = text
    await flushPromises()
  }
  return { requests, noteFiles, files, paths, write }
}

describe('useNotePaths', () => {
  it('sends no call while no reply links a note by identifier', async () => {
    const replies = openReplies('See [[Peas]]')

    await replies.write('Sow [[Beans]] and [peas](numen:Peas.md)')

    expect(replies.requests).toEqual([])
  })

  it('sends one call for a new identifier in an arriving answer', async () => {
    const replies = openReplies(`See [[${PEAS}]]`)
    await flushPromises()
    expect(replies.requests).toEqual([`[[${PEAS}]]`])

    for (const text of ['Sow', `Sow [[${BEANS}`, `Sow [[${BEANS}]]`, `Sow [[${BEANS}]] in May`])
      await replies.write(text)

    expect(replies.requests).toEqual([`[[${PEAS}]]`, `[[${PEAS}]]\n[[${BEANS}]]`])
    expect(replies.paths?.value).toEqual(
      new Map([
        [PEAS, 'Peas.md'],
        [BEANS, 'Beans.md'],
      ]),
    )
  })

  it('sends the call again when the files of the vault change', async () => {
    const replies = openReplies(`See [[${PEAS}]]`)
    await flushPromises()

    replies.noteFiles.set(PEAS, 'Beds/Peas.md')
    replies.files.value = [createVaultFile('Beds/Peas.md', true, false)]
    await flushPromises()

    expect(replies.paths?.value).toEqual(new Map([[PEAS, 'Beds/Peas.md']]))
  })
})
