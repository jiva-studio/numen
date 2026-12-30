/**
 * Invented saved searches over harbor logbooks, read from the fixtures of testdata/api and varied
 * for the tests and the stories.
 */
import response from '../../../testdata/api/GetResults.response.json'
import type { GetResultsResponse, ListSearchFunctionsResponse, ResultsChange } from '../api/types'
import type { SearchResult } from '../api/searchResult'

/** The path of the saved search note every fixture answers for. */
export const NOTE_PATH = 'Harbor/Harbor master - winter storms.md'

/** The cached results of the note: two passages and a whole file, computed at 09:30 UTC on 14 November 2026. */
export const HARBOR = response as GetResultsResponse

/** The first notice of the watch: the record as it is. */
export const COMPUTED: ResultsChange = { computedAt: HARBOR.computedAt, isRunning: false }

/** A fourth result, which the next run finds. */
export const LIGHTHOUSE_RESULT: SearchResult = {
  path: 'Logbooks/1912.pdf',
  title: '1912',
  kind: 'pdf',
  place: { page: 3 },
  text: 'The keeper lit the lamp early; the harbor master had the boats hauled up.',
  start: 5120,
  length: 940,
  line: 41,
  uri: 'numen:Logbooks/1912.pdf?start=5120&length=940',
  score: 0.77,
}

/** A second passage of the logbook of 1911. */
export const SECOND_1911_RESULT: SearchResult = {
  path: 'Logbooks/1911.pdf',
  title: '1911',
  kind: 'pdf',
  place: { page: 52 },
  text: 'Ice on the quay; no boat went out for a week.',
  start: 190400,
  length: 820,
  line: 1460,
  uri: 'numen:Logbooks/1911.pdf?start=190400&length=820',
  score: 0.71,
}

/** The results after the next run: the three of HARBOR and one more. */
export const HARBOR_REFRESHED: GetResultsResponse = {
  ...HARBOR,
  computedAt: '2026-11-14T10:05:00Z',
  results: [...HARBOR.results, LIGHTHOUSE_RESULT],
}

/** The results of HARBOR with a second passage of the logbook of 1911. */
export const HARBOR_TWO_LOGBOOK_PASSAGES: GetResultsResponse = {
  ...HARBOR,
  results: [...HARBOR.results, SECOND_1911_RESULT],
}

/** A note never computed yet. */
export const NEVER_COMPUTED: GetResultsResponse = {
  ...HARBOR,
  computedAt: '',
  order: '',
  results: [],
}

/** A run that found nothing. */
export const NOTHING_FOUND: GetResultsResponse = { ...HARBOR, results: [] }

/** A note whose query the core rejects: the problem points into the query and the last good results stay. */
export const MISSPELLED: GetResultsResponse = {
  ...HARBOR,
  query: 'kind in ["note", "pdf"]\n&& meanin("the harbor master in a winter storm")',
  failedAt: '2026-11-14T09:41:00Z',
  failure: 'error.queryProblems',
  errors: [
    {
      line: 2,
      column: 4,
      message: 'searchQuery.unknownFunction',
      params: { name: 'meanin' },
      suggestion: 'meaning',
    },
  ],
}

/** A warning of the core about the run. */
export const WARNING =
  'the conditions found more than 10000 passages; the query was applied to the first 10000'

/** A run in fused order, with a warning. */
export const FUSED: GetResultsResponse = {
  ...HARBOR,
  order: 'fused',
  warnings: [{ message: 'searchQuery.tooManyPassages', params: { count: '10000' } }],
}

/** The reason the window shows for a failed last run. */
export const FAILURE_REASON = 'internal error'

/** A last run that failed at 09:41 UTC; the results are those of the good run at 09:30. */
export const FAILED_LAST_RUN: GetResultsResponse = {
  ...HARBOR,
  failedAt: '2026-11-14T09:41:00Z',
  failure: 'the core did not answer',
}

/** The error of a run whose reranking service did not answer. */
export const RERANKER_BUSY =
  'reranking through Local reranker failed: the service is busy'

/** A last run that failed at 09:41 UTC on a busy reranking service; the results are those of 09:30. */
export const FAILED_ON_RERANKER: GetResultsResponse = {
  ...HARBOR,
  failedAt: '2026-11-14T09:41:00Z',
  failure: RERANKER_BUSY,
  errors: [
    {
      line: 0,
      column: 0,
      message: 'searchQuery.rerankFailed.busy',
      params: { name: 'Local reranker' },
    },
  ],
}

/** A run in progress over the results of 09:30. */
export const RUNNING: GetResultsResponse = { ...HARBOR, isRunning: true }

/** Results a run will replace. */
export const STALE: GetResultsResponse = { ...HARBOR, isStale: true }

/** The catalog of the search language: three functions, one of them from a plugin, and two stages. */
export const FUNCTIONS: ListSearchFunctionsResponse = {
  functions: [
    {
      name: 'words',
      kind: 'function',
      summary: 'passages with these words',
      description: 'Finds passages that contain every word of the text.',
      example: 'words("lighthouse keeper")',
      signatures: ['words(text)'],
    },
    {
      name: 'meaning',
      kind: 'function',
      summary: 'passages close in meaning',
      description: 'Finds passages that say something close to the text, even in other words.',
      example: 'meaning("a night at sea")',
      signatures: ['meaning(text)'],
    },
    {
      name: 'hasTag',
      kind: 'function',
      summary: 'notes with this tag',
      description: 'Finds notes that carry the tag you give.',
      example: 'hasTag("harbor")',
      signatures: ['hasTag(name)'],
    },
    {
      name: 'top',
      kind: 'stage',
      summary: 'keep the first N',
      description: 'Keeps only the first results; give how many.',
      example: 'words("gale").top(10)',
      signatures: ['.top(count)'],
    },
    {
      name: 'rerank',
      kind: 'stage',
      summary: 'reorder the best results with a reranking model',
      description:
        'Reorders the best results with a reranking model, which judges how well each passage answers the question you give.',
      example: 'words("gale").rerank("storm damage")',
      signatures: ['.rerank(question)'],
    },
  ],
}
