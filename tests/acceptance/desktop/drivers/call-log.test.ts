import { EventEmitter } from 'node:events'
import type { Page } from 'playwright/test'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CallLog } from './call-log.js'

const createRequest = (path: string, method = 'PUT', errorText?: string) => ({
  url: () => `https://127.0.0.1:4000${path}`,
  method: () => method,
  failure: () => (errorText === undefined ? null : { errorText }),
})

describe('CallLog', () => {
  const page = new EventEmitter()
  let log: CallLog

  beforeEach(() => {
    vi.useFakeTimers({ now: new Date('2026-03-14T09:30:00.000Z') })
    page.removeAllListeners()
    log = new CallLog()
    log.follow(page as unknown as Page)
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('keeps the start, the end and the status of a call', () => {
    const request = createRequest('/md.numen.sync/GetStatus')
    page.emit('request', request)
    vi.advanceTimersByTime(1500)
    page.emit('response', { request: () => request, status: () => 200 })
    page.emit('requestfinished', request)
    expect(log.format()).toBe('09:30:00.000  09:30:01.500  200  md.numen.sync/GetStatus\n')
  })

  it('shows a call that has not ended, with and without an answer', () => {
    const stream = createRequest('/md.numen.sync/WatchStatus')
    page.emit('request', stream)
    page.emit('response', { request: () => stream, status: () => 200 })
    page.emit('request', createRequest('/numen.v1.VaultsService/ListVaults', 'POST'))
    expect(log.format()).toBe(
      '09:30:00.000  not ended     200  md.numen.sync/WatchStatus\n' +
        '09:30:00.000  not ended     no answer  numen.v1.VaultsService/ListVaults\n',
    )
  })

  it('names the failure of a call', () => {
    const request = createRequest('/md.numen.sync/GetStatus', 'PUT', 'net::ERR_ABORTED')
    page.emit('request', request)
    page.emit('requestfailed', request)
    expect(log.format()).toBe('09:30:00.000  09:30:00.000  no answer  md.numen.sync/GetStatus  net::ERR_ABORTED\n')
  })

  it('leaves out the files of the page', () => {
    page.emit('request', createRequest('/built/index.js', 'GET'))
    page.emit('request', createRequest('/plugin/md.numen.sync/index.js', 'GET'))
    expect(log.format()).toBe('')
  })
})
