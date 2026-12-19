/**
 * The search of the text of the vault, asked through the real search client of a SearchService held in memory.
 */
import { describe, expect, it } from 'vitest'
import { Code, ConnectError } from '@connectrpc/connect'
import { SEARCH_MODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { formatErrorMessage } from '@numen/result'
import { createMobileClients } from '@/shared/api/clients'
import { createFileApi } from './files'

describe('createFileApi.findText', () => {
  it('asks for words or meaning and answers each file once, best first', async () => {
    const asked: { query: string; mode: number; searchId: string }[] = []
    const transport = createCoreTransport({
      search: {
        searchText: (request) => {
          asked.push({ query: request.query, mode: request.mode, searchId: request.searchId })
          return {
            results: [
              { path: 'Beds/Tomatoes.md', text: 'Stake them in June' },
              { path: 'Plans/Watering schedule.md', text: 'Water the tomatoes in June' },
              { path: 'Beds/Tomatoes.md', text: 'June harvest' },
            ],
          }
        },
      },
    })
    const search = createFileApi(createMobileClients(transport))

    const signal = new AbortController().signal
    const answer = await search.findText('june', signal, 'words')
    await search.findText('june', signal, 'meaning')

    expect(answer).toStrictEqual({
      ok: true,
      value: new Map([
        ['Beds/Tomatoes.md', [{ text: 'Stake them in June', isMatch: false }]],
        ['Plans/Watering schedule.md', [{ text: 'Water the tomatoes in June', isMatch: false }]],
      ]),
    })
    expect(asked).toMatchObject([
      { query: 'june', mode: SEARCH_MODE.WORDS },
      { query: 'june', mode: SEARCH_MODE.MEANING },
    ])
    expect(asked[0]?.searchId).not.toBe('')
    expect(asked[0]?.searchId).not.toBe(asked[1]?.searchId)
  })

  it('keeps a late word visible and marks the range returned by the core', async () => {
    const text =
      '# Garden\n\nThe marigolds bloom along the fence. The compost is turned every two weeks.'
    const start = text.indexOf('weeks')
    const transport = createCoreTransport({
      search: {
        searchText: () => ({
          results: [{ path: 'Garden.md', text, matchRanges: [{ start, end: start + 5 }] }],
        }),
      },
    })
    const search = createFileApi(createMobileClients(transport))
    const answer = await search.findText('weeks', new AbortController().signal, 'words')

    expect(answer).toStrictEqual({
      ok: true,
      value: new Map([
        [
          'Garden.md',
          [
            { text: '…', isMatch: false },
            { text: 'turned every two ', isMatch: false },
            { text: 'weeks', isMatch: true },
            { text: '.', isMatch: false },
          ],
        ],
      ]),
    })
  })

  it('cancels the search in the core by its id when the caller stops waiting', async () => {
    const cancelled: string[] = []
    let asked = ''
    const controller = new AbortController()
    const transport = createCoreTransport({
      search: {
        searchText: (request) => {
          asked = request.searchId
          controller.abort()
          return { results: [] }
        },
        cancelSearch: (request) => {
          cancelled.push(request.searchId)
          return {}
        },
      },
    })
    const search = createFileApi(createMobileClients(transport))

    await search.findText('june', controller.signal, 'words')

    expect(cancelled).toStrictEqual([asked])
  })

  it('answers the failure of the core as text', async () => {
    const transport = createCoreTransport({
      search: {
        searchText: () => {
          throw new ConnectError('the index is closed', Code.Internal)
        },
      },
    })
    const search = createFileApi(createMobileClients(transport))

    const answer = await search.findText('june', new AbortController().signal, 'words')

    expect(answer).toStrictEqual({
      ok: false,
      error: formatErrorMessage(new ConnectError('the index is closed', Code.Internal)),
    })
  })
})
