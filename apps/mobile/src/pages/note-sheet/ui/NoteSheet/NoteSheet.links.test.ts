/**
 * A link in a note, on a phone.
 *
 * This window has no address bar either, and a note may have been synced from
 * anywhere. What the phone draws of a note is the text itself, so no address a
 * note writes becomes one the WebView could be sent to. Drawn as prose the same
 * note gives three, which is what this holds the phone away from.
 */
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { NoteApi } from '@/entities/note'
import { NoteHarness } from '../../testing/NoteHarness'

/** Every way a note writes an address, in one note. */
const WRITTEN = [
  '[press](https://evil.example/marked)',
  '<https://evil.example/angled>',
  'https://evil.example/bare',
  '<a href="https://evil.example/raw">raw</a>',
  '<img src="https://evil.example/pixel.png">',
  '[[a note]]',
].join('\n\n')

const createNotes = (body: string): Pick<NoteApi, 'readNote' | 'writeNote'> => ({
  readNote: vi.fn().mockResolvedValue({ ok: true, value: { prose: body, stamp: null } }),
  writeNote: vi.fn().mockResolvedValue({ ok: true, value: null }),
})

describe('NoteSheet link safety', () => {
  it('renders no navigable link or image elements from markdown or HTML in note text', async () => {
    const sheet = mount(NoteHarness, {
      props: { notes: createNotes(WRITTEN), path: 'Synced.md' },
      attachTo: document.body,
    })
    await flushPromises()

    // The note is shown, and every address in it is shown as the words it is.
    expect(sheet.get('textarea').element.value).toContain('evil.example')
    const reaching = document.querySelectorAll('a[href], area[href], img[src], form[action]')
    expect([...reaching].map((each) => each.outerHTML)).toStrictEqual([])

    sheet.unmount()
  })
})
