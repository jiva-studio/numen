/**
 * The dialog that links a new device in a real browser: it keeps one box from the first frame to the end, and each
 * step stays on one line. Every value here is invented.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { userEvent } from 'vitest/browser'
import { mount, type VueWrapper } from '@vue/test-utils'
import '@numen/ui/styles.css'
import type { LinkInfo } from '@/entities/identity'
import type { LinkCalls } from '../../lib/types'
import { HostHarness } from '../../testing/DialogHarness'
import { createInfo } from '../../testing/linkStory'

const wrappers: VueWrapper[] = []
const hosts: HTMLElement[] = []

afterEach(() => {
  for (const wrapper of wrappers.splice(0)) wrapper.unmount()
  for (const host of hosts.splice(0)) host.remove()
})

const ok = <T>(value: T) => Promise.resolve({ ok: true as const, value })

const peer = (overrides: Partial<LinkInfo> = {}): LinkInfo =>
  createInfo({
    phase: 'confirmPeer',
    peerName: 'Phone',
    peerFingerprint: '1111 2222 3333 4444 5555 6666 7777 8888',
    ...overrides,
  })

function createCore() {
  let current = createInfo({ phase: 'waitingForChannel', qrText: '' })
  const calls: LinkCalls = {
    start: () => ok(current),
    get: () => ok(current),
    decide: (isApproved) => {
      current = isApproved
        ? peer({ phase: 'linked' })
        : peer({ phase: 'failed', reason: 'declined' })
      return ok(undefined)
    },
    confirmJoin: () => ok(undefined),
    cancel: () => ok(undefined),
  }
  return { calls, move: (info: LinkInfo) => (current = info) }
}

function draw(calls: LinkCalls): void {
  const host = document.createElement('div')
  host.className = 'numen'
  host.style.cssText = 'position:relative;width:1100px;height:720px'
  document.body.append(host)
  hosts.push(host)
  wrappers.push(mount(HostHarness, { props: { calls, stallMs: 1500 }, attachTo: host }))
}

const getDialog = (): HTMLElement => {
  const dialog = document.querySelector<HTMLElement>('[role="dialog"]')
  if (dialog === null) throw new Error('no dialog')
  return dialog
}

const findText = (text: string) =>
  vi.waitFor(
    () => {
      if (!getDialog().textContent?.includes(text)) throw new Error(`no "${text}" yet`)
    },
    { timeout: 8000 },
  )

const press = async (name: string): Promise<void> => {
  const button = Array.from(getDialog().querySelectorAll('button')).find(
    (one) => one.textContent?.trim() === name,
  )
  if (button === undefined) throw new Error(`no button "${name}"`)
  await userEvent.click(button)
}

const readBox = () => {
  const { x, y, width, height } = getDialog().getBoundingClientRect()
  return { x, y, width, height }
}

const readStepLines = (): number[] =>
  Array.from(getDialog().querySelectorAll('ol li span:nth-child(2)')).map((label) => {
    const range = document.createRange()
    range.selectNodeContents(label)
    return range.getClientRects().length
  })

describe('the dialog that links a new device, drawn', () => {
  it('keeps one box through preparing, the stall, the QR code, the approval, the decline and the end', async () => {
    const core = createCore()
    draw(core.calls)
    await findText('Copy link')
    const boxes = { preparing: readBox() }
    expect(readStepLines()).toStrictEqual([1, 1])

    await findText('The link did not start')
    const stalled = readBox()

    core.move(createInfo())
    await press('Try again')
    await vi.waitFor(() => expect(getDialog().querySelector('svg[role="img"]')).not.toBeNull())
    const qr = readBox()

    core.move(peer())
    await findText('Phone')
    const approve = readBox()
    expect(readStepLines()).toStrictEqual([1, 1])

    await press("Don't link")
    await findText('The new device was declined.')
    const failed = readBox()

    core.move(peer())
    await press('Try again')
    await findText('Link device')
    await press('Link device')
    await findText('Phone linked')
    const linked = readBox()

    expect({ stalled, qr, approve, failed, linked }).toStrictEqual({
      stalled: boxes.preparing,
      qr: boxes.preparing,
      approve: boxes.preparing,
      failed: boxes.preparing,
      linked: boxes.preparing,
    })
  })
})
