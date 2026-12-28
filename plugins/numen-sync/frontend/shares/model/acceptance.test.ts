import { effectScope } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AcceptInvitationClient, RequestStatus } from '../api/invitations'
import { createAcceptanceView } from './acceptance'
import { ReportedError } from '@numen/plugin-sdk'

const PREVIEW = {
  folder: 'Food',
  ownerFingerprint: 'AAAA BBBB',
  expiresAt: '2026-11-25T12:00:00Z',
  isReadOnly: true,
}
const status = (patch: Partial<RequestStatus>): RequestStatus => ({
  phase: 'connecting',
  folder: 'Food',
  ownerFingerprint: 'AAAA BBBB',
  expiresAt: '2026-11-25T12:00:00Z',
  ...patch,
})

const createClient = (statuses: RequestStatus[]): AcceptInvitationClient => ({
  readSharePreview: vi.fn(() => Promise.resolve(PREVIEW)),
  acceptShareInvitation: vi.fn(() =>
    Promise.resolve({ requestId: 'r1', folder: 'Food', ownerFingerprint: 'AAAA BBBB' }),
  ),
  getShareInvitationStatus: vi.fn(() =>
    Promise.resolve(statuses.length > 1 ? (statuses.shift() as RequestStatus) : statuses[0]!),
  ),
})

const create = (client: AcceptInvitationClient) =>
  createAcceptanceView({ client, close: vi.fn(), refreshMs: 1000 })

afterEach(() => vi.useRealTimers())

describe('the dialog that accepts a shared folder', () => {
  it('starts with empty fields in the link phase', () => {
    const view = create(createClient([]))

    expect([
      view.text,
      view.previewError,
      view.phase,
      view.code,
      view.reason,
      view.error,
    ]).toStrictEqual(['', '', 'link', '', '', ''])
  })

  it('shows what the pasted link offers, and trims the text', async () => {
    const client = createClient([])
    const view = create(client)

    await view.setLink('  numen-share:abc ')

    expect(client.readSharePreview).toHaveBeenCalledWith('numen-share:abc')
    expect(view.preview).toStrictEqual(PREVIEW)
  })

  it('shows the words of a link the backend refuses', async () => {
    const client = createClient([])
    vi.mocked(client.readSharePreview).mockRejectedValue(new ReportedError('The link expired'))
    const view = create(client)

    await view.setLink('numen-share:abc')

    expect([view.preview, view.previewError]).toStrictEqual([undefined, 'The link expired'])
  })

  it('drops the answer of a link that was replaced before the answer came', async () => {
    const answers = new Map<string, (value: typeof PREVIEW) => void>()
    const client = createClient([])
    vi.mocked(client.readSharePreview).mockImplementation(
      (link) => new Promise((resolve) => answers.set(link, resolve)),
    )
    const view = create(client)

    const first = view.setLink('first')
    const second = view.setLink('second')
    answers.get('second')?.({ ...PREVIEW, folder: 'Second' })
    answers.get('first')?.({ ...PREVIEW, folder: 'First' })
    await Promise.all([first, second])

    expect(view.preview?.folder).toBe('Second')
  })

  it('shows the code while the owner decides, and the folder once it is allowed', async () => {
    vi.useFakeTimers()
    const client = createClient([
      status({ phase: 'waiting', code: '482913' }),
      status({ phase: 'received', code: '482913' }),
    ])
    const view = create(client)
    await view.setLink('numen-share:abc')

    await view.accept()
    expect([view.phase, view.code]).toStrictEqual(['waiting', '482913'])
    await vi.advanceTimersByTimeAsync(1000)

    expect(client.acceptShareInvitation).toHaveBeenCalledWith({
      link: 'numen-share:abc',
      deviceName: '',
    })
    expect(view.phase).toBe('received')
    const asked = vi.mocked(client.getShareInvitationStatus).mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)
    expect(vi.mocked(client.getShareInvitationStatus).mock.calls.length).toBe(asked)
  })

  it.each(['declined', 'used', 'expired'] as const)('ends as %s', async (phase) => {
    const view = create(createClient([status({ phase })]))
    await view.setLink('numen-share:abc')

    await view.accept()

    expect([view.phase, view.code, view.reason]).toStrictEqual([phase, '', ''])
  })

  it('ends as failed with the reason the backend gives', async () => {
    const view = create(createClient([status({ phase: 'failed', error: 'The owner is offline' })]))
    await view.setLink('numen-share:abc')

    await view.accept()

    expect([view.phase, view.reason]).toStrictEqual(['failed', 'The owner is offline'])
  })

  it('ends as failed with the sentence of the key the backend gives', async () => {
    const view = create(
      createClient([
        status({
          phase: 'failed',
          error: 'error.folderInSharedFolder',
          params: { folder: 'Food/Fruit', shared: 'Food' },
        }),
      ]),
    )
    await view.setLink('numen-share:abc')

    await view.accept()

    expect(view.reason).toBe('«Food/Fruit» is inside the shared folder «Food»')
  })

  it('goes back to the link with the words of a request the backend refuses', async () => {
    const client = createClient([])
    vi.mocked(client.acceptShareInvitation).mockRejectedValue(new ReportedError('No identity'))
    const view = create(client)
    await view.setLink('numen-share:abc')

    await view.accept()

    expect([view.phase, view.error]).toStrictEqual(['link', 'No identity'])
  })

  it('stops asking about a request after the asks keep failing, and ends it as failed', async () => {
    vi.useFakeTimers()
    const client = createClient([])
    vi.mocked(client.getShareInvitationStatus).mockRejectedValue(new ReportedError('No identity'))
    const view = create(client)
    await view.setLink('numen-share:abc')

    const accepting = view.accept()
    await vi.advanceTimersByTimeAsync(30_000)
    await accepting
    const asked = vi.mocked(client.getShareInvitationStatus).mock.calls.length
    await vi.advanceTimersByTimeAsync(30_000)

    expect(vi.mocked(client.getShareInvitationStatus).mock.calls.length).toBe(asked)
    expect(asked).toBeLessThanOrEqual(10)
    expect(view.phase).toBe('failed')
  })

  it('clears preview error on whitespace-only link and drops stale preview rejections', async () => {
    const rejectors = new Map<string, (err: Error) => void>()
    const client = createClient([])
    vi.mocked(client.readSharePreview).mockRejectedValueOnce(new ReportedError('bad link'))
    const view = create(client)

    await view.setLink('bad')
    expect(view.previewError).toBe('bad link')

    vi.mocked(client.readSharePreview).mockClear()
    await view.setLink('   ')
    expect(view.previewError).toBe('')
    expect(client.readSharePreview).not.toHaveBeenCalled()

    vi.mocked(client.readSharePreview).mockImplementation(
      (link) =>
        new Promise((resolve, reject) => {
          if (link === 'first') rejectors.set(link, reject)
          else resolve(PREVIEW)
        }),
    )
    const first = view.setLink('first')
    const second = view.setLink('second')
    rejectors.get('first')?.(new ReportedError('stale error'))
    await Promise.all([first, second])
    expect(view.previewError).toBe('')
  })

  it('trims the link, clears prior error, and enters connecting phase while accepting', async () => {
    const client = createClient([status({ phase: 'received' })])
    vi.mocked(client.acceptShareInvitation).mockRejectedValueOnce(new ReportedError('first try'))
    const view = create(client)
    await view.setLink('  numen-share:abc  ')

    await view.accept()
    expect(view.error).toBe('first try')

    let resolveAccept!: (value: {
      requestId: string
      folder: string
      ownerFingerprint: string
    }) => void
    vi.mocked(client.acceptShareInvitation).mockImplementationOnce(
      () => new Promise((resolve) => (resolveAccept = resolve)),
    )
    const pending = view.accept()
    expect(view.error).toBe('')
    expect(view.phase).toBe('connecting')
    resolveAccept({ requestId: 'r1', folder: 'Food', ownerFingerprint: 'AAAA BBBB' })
    await pending

    expect(client.acceptShareInvitation).toHaveBeenLastCalledWith({
      link: 'numen-share:abc',
      deviceName: '',
    })
  })

  it('records status errors, retries transient failures, and resets the failure streak on success', async () => {
    vi.useFakeTimers()
    const client = createClient([])
    vi.mocked(client.getShareInvitationStatus)
      .mockRejectedValueOnce(new ReportedError('blip 1'))
      .mockRejectedValueOnce(new ReportedError('blip 2'))
      .mockRejectedValueOnce(new ReportedError('blip 3'))
      .mockResolvedValueOnce(status({ phase: 'waiting', code: '111222' }))
      .mockRejectedValueOnce(new ReportedError('blip 4'))
      .mockRejectedValueOnce(new ReportedError('blip 5'))
      .mockRejectedValueOnce(new ReportedError('blip 6'))
      .mockResolvedValueOnce(status({ phase: 'received', code: '111222' }))
    const view = create(client)
    await view.setLink('numen-share:abc')

    await view.accept()
    expect(view.error).toBe('blip 1')

    await vi.advanceTimersByTimeAsync(7000)
    expect(view.phase).toBe('received')
  })

  it('stops polling when its Vue effect scope is disposed', async () => {
    vi.useFakeTimers()
    const client = createClient([status({ phase: 'waiting', code: '482913' })])
    const scope = effectScope()
    const view = scope.run(() => create(client))!
    await view.setLink('numen-share:abc')
    await view.accept()

    scope.stop()
    const asked = vi.mocked(client.getShareInvitationStatus).mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)
    expect(vi.mocked(client.getShareInvitationStatus).mock.calls.length).toBe(asked)
  })
})
