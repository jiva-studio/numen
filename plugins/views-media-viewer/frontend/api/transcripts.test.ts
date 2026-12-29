import { describe, expect, it } from 'vitest'
import { createMockVaultTexts } from '@numen/plugin-sdk/testing'
import { createTranscripts } from './transcripts'
import { findSegmentTime, getCues, getSegments } from './segments'

const transcript = {
  id: 'md.test.transcription/k',
  path: 'talks/river.mp3',
  pluginId: 'md.test.transcription',
  key: 'k',
  sourceVersionId: '',
  kind: 'transcript',
  isPartial: false,
  createTime: new Date(0),
}

const cues = [
  { text: 'The river is high.', from: 0, to: 1500 },
  { text: 'The heron waits.', from: 1500, to: 4000 },
]

describe('the transcript of a recording', () => {
  it('turns cues into segments and back', () => {
    expect(getSegments(cues)[1]).toEqual({ text: 'The heron waits.\n', selector: { t: [1.5, 4] } })
    expect(getCues(getSegments(cues))).toEqual(cues)
  })

  it('drops only the line breaks at the end of a cue', () => {
    const segments = [{ text: 'One\ntwo \n\n', selector: { t: [0, 1] } }]
    expect(getCues(segments)).toEqual([{ text: 'One\ntwo ', from: 0, to: 1000 }])
  })

  it('finds the moment the segment at a span begins', () => {
    const segments = getSegments(cues)
    expect(findSegmentTime(segments, { start: 20, end: 25 })).toBe(1500)
    expect(findSegmentTime(segments, { start: 500, end: 501 })).toBeNull()
  })

  it('reads the live transcript and saves an edit as a version made from it', async () => {
    const texts = createMockVaultTexts('md.numen.views.media.viewer')
    texts.setLive(transcript, getSegments(cues))
    const transcripts = createTranscripts(() => texts)

    expect(await transcripts.readTranscript('talks/river.mp3')).toEqual(cues)
    await transcripts.writeTranscript('talks/river.mp3', [
      cues[0]!,
      { ...cues[1]!, text: 'The heron waits still.' },
    ])

    expect(texts.edits.map((one) => one.version.sourceVersionId)).toEqual([transcript.id])
    expect((await transcripts.readTranscript('talks/river.mp3'))[1]?.text).toBe(
      'The heron waits still.',
    )
  })

  it('reads no cues where the file has no transcript', async () => {
    const transcripts = createTranscripts(() => createMockVaultTexts())
    expect(await transcripts.readTranscript('talks/river.mp3')).toEqual([])
    await expect(transcripts.writeTranscript('talks/river.mp3', cues)).rejects.toThrow()
  })

  it('reads a live text without times as its prose, and no cues', async () => {
    const texts = createMockVaultTexts('md.numen.views.media.viewer')
    const article = { ...transcript, path: 'links/tide.md', kind: 'article' }
    texts.setLive(article, [
      { text: 'A tidal mill stored seawater.\n' },
      { text: 'It turned at the ebb.\n' },
    ])
    const transcripts = createTranscripts(() => texts)

    expect(await transcripts.readArticle('links/tide.md')).toBe(
      'A tidal mill stored seawater.\nIt turned at the ebb.',
    )
    expect(await transcripts.readTranscript('links/tide.md')).toEqual([])
  })

  it('reads no prose where the live text has times or there is none', async () => {
    const texts = createMockVaultTexts('md.numen.views.media.viewer')
    texts.setLive(transcript, getSegments(cues))
    const transcripts = createTranscripts(() => texts)

    expect(await transcripts.readArticle('talks/river.mp3')).toBe('')
    expect(await transcripts.readArticle('talks/none.mp3')).toBe('')
  })
})
