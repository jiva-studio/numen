import { describe, expect, it } from 'vitest'
import { getSampleNoteGraph, SAMPLE_FOCUS } from './sample'

const listTitles = (path: string, relation: string): string[] =>
  getSampleNoteGraph(path)
    .related.filter((one) => one.relation === relation)
    .map((one) => one.title)

describe('the sample plex', () => {
  it('has a note in every relation to its first focus', () => {
    const relations = getSampleNoteGraph(SAMPLE_FOCUS).related.map((one) => one.relation)

    expect(new Set(relations)).toStrictEqual(
      new Set(['parent', 'child', 'sibling', 'jump', 'reference']),
    )
  })

  it('has notes around every note of it', () => {
    for (const { path } of getSampleNoteGraph(SAMPLE_FOCUS).related) {
      const graph = getSampleNoteGraph(path)
      expect(graph.focus.path).toBe(path)
      expect(graph.related.length).toBeGreaterThan(0)
    }
  })

  it('answers each link from its other end', () => {
    expect(listTitles('Herbs', 'parent')).toStrictEqual(['Garden'])
    expect(listTitles('Herbs', 'sibling')).toStrictEqual(['Roses'])
    expect(listTitles('Seasons', 'jump')).toStrictEqual(['Garden'])
    expect(getSampleNoteGraph('Weather').related).toMatchObject([
      { path: 'Garden', relation: 'reference', direction: 'incoming' },
    ])
  })
})
