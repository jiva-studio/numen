/** Where a card lands, and which runs draw a drop target of their own. */
import { describe, expect, it } from 'vitest'
import type { CardModel } from './card'
import { getRunEndPoint, HEAD, type DeckCard, type DeckSection } from './deck'
import { getGrid, isMoved } from './grid'

const CUTS: readonly CardModel[] = [{ name: 'Animal', fields: ['Name'] }]
const SECTIONS: readonly DeckSection[] = [
  { id: 'roots', name: 'Roots' },
  { id: 'leaves', name: 'Leaves' },
]
const card = (id: string, section: string | null): DeckCard => ({
  id,
  section,
  cardModel: 'Animal',
  filled: [],
})

const createGrid = (
  cards: readonly DeckCard[],
  sections: readonly DeckSection[] = [],
  dragCard: string | null = null,
) => getGrid({ cards, sections, cardModels: CUTS }, dragCard)

describe('getGrid, the drop target a run draws', () => {
  it('draws no drop target for the cards before the first section where there is no section', () => {
    expect(createGrid([], []).runs.map((run) => run.isDropTarget)).toEqual([false])
  })

  it('draws a drop target for the empty head of a deck that has sections', () => {
    expect(createGrid([], SECTIONS).runs[0]?.isDropTarget).toBe(true)
  })

  it('draws none for a head holding cards, the first of them being landed on', () => {
    expect(createGrid([card('a', null)], SECTIONS).runs[0]?.isDropTarget).toBe(false)
  })

  it('draws none for a run under a section, its heading being landed on', () => {
    const runs = createGrid([card('a', 'roots')], SECTIONS).runs
    expect(runs.slice(1).map((run) => run.isDropTarget)).toEqual([false, false])
  })

  it('remains a card naming a section that is not there before the first section', () => {
    const runs = createGrid([card('a', 'gone')], SECTIONS).runs
    expect(runs[0]?.tiles.map((tile) => [tile.id, tile.section])).toEqual([['a', null]])
  })
})

describe('isMoved', () => {
  const getRuns = (cards: readonly DeckCard[]) => createGrid(cards, SECTIONS).runs
  const RUNS = getRuns([card('a', null), card('b', null), card('c', 'roots')])

  it('moves nothing dropped on itself', () => {
    expect(isMoved(RUNS, 'a', 'a')).toBe(false)
  })

  it('moves nothing dropped at the head when it is the first card there', () => {
    expect(isMoved(RUNS, 'a', HEAD)).toBe(false)
    expect(isMoved(RUNS, 'b', HEAD)).toBe(true)
  })

  it('moves a card dropped at the head of a deck with no card', () => {
    expect(isMoved([], 'a', HEAD)).toBe(true)
  })

  it('moves nothing dropped at the end of the run it ends', () => {
    expect(isMoved(RUNS, 'c', getRunEndPoint('roots'))).toBe(false)
    expect(isMoved(RUNS, 'a', getRunEndPoint('roots'))).toBe(true)
  })

  it('moves a card dropped at the end of a run holding none', () => {
    expect(isMoved(RUNS, 'a', getRunEndPoint('leaves'))).toBe(true)
  })

  it('moves a card dropped at the end of a run that is not there', () => {
    expect(isMoved(RUNS, 'a', getRunEndPoint('gone'))).toBe(true)
  })

  it('moves a card dropped before another card, or at the end of nothing', () => {
    expect(isMoved(RUNS, 'a', 'c')).toBe(true)
    expect(isMoved(RUNS, 'a', null)).toBe(true)
  })
})

describe('getGrid, the tiles and the runs', () => {
  const CUTS: readonly CardModel[] = [
    { name: 'Animal', fields: ['Name', 'Height', 'Weight'] },
    { name: 'Word', fields: ['Word', 'Meaning'] },
  ]
  const CARDS: readonly DeckCard[] = [
    {
      id: 'llama',
      section: null,
      cardModel: 'Animal',
      filled: [
        { field: 'Name', text: 'Llama' },
        { field: 'Height', text: '45"' },
      ],
    },
    { id: 'yak', section: null, cardModel: 'Animal', filled: [] },
  ]

  const createGrid = (
    cards: readonly DeckCard[],
    sections: readonly DeckSection[] = [],
    dragCard: string | null = null,
  ) => getGrid({ cards, sections, cardModels: CUTS }, dragCard)

  const getTiles = (deck: ReturnType<typeof getGrid>) => deck.runs.flatMap((run) => run.tiles)

  it('remains the plus last, and counts it among the tiles', () => {
    const displayedGrid = createGrid(CARDS)
    expect(getTiles(displayedGrid).map((tile) => tile.at)).toEqual([1, 2])
    expect(displayedGrid.runs[0]?.plusAt).toBe(3)
    expect(displayedGrid.of).toBe(3)
  })

  it('is one tile, the plus, where there are no cards', () => {
    const displayedGrid = createGrid([])
    expect(getTiles(displayedGrid)).toEqual([])
    expect(displayedGrid.runs[0]?.plusAt).toBe(1)
    expect(displayedGrid.of).toBe(1)
  })

  it('lays every field the card model asks for out under its own name, the first included', () => {
    const tile = getTiles(createGrid(CARDS))[0]
    expect(tile?.filled.map((each) => each.field)).toEqual(['Name', 'Height', 'Weight'])
    expect(tile?.isKnown).toBe(true)
  })

  it('remains the first field where the card wrote it, currently every other', () => {
    const tile = getTiles(createGrid(CARDS))[0]
    expect(tile?.filled[0]).toEqual({
      field: 'Name',
      text: 'Llama',
      isDeclared: true,
      at: 1,
      index: 1,
      key: 'Name#1',
      isLast: true,
    })
  })

  it('notifies every tile how many stand in the grid, the plus among them', () => {
    expect(getTiles(createGrid(CARDS)).map((tile) => tile.of)).toEqual([3, 3])
  })

  it('counts the values under a field from one, the first field among them', () => {
    const response: readonly DeckCard[] = [
      {
        id: 'x',
        section: null,
        cardModel: 'Animal',
        filled: [
          { field: 'Name', text: 'Alpaca' },
          { field: 'Name', text: 'Vicuña' },
        ],
      },
    ]
    const filled = getTiles(createGrid(response))[0]?.filled ?? []
    expect(filled.filter((each) => each.field === 'Name').map((each) => each.index)).toEqual([1, 2])
  })

  it('marks the last box standing for each field, which is where a mark is returned', () => {
    const response: readonly DeckCard[] = [
      {
        id: 'x',
        section: null,
        cardModel: 'Animal',
        filled: [
          { field: 'Name', text: 'Alpaca' },
          { field: 'Name', text: 'Vicuña' },
        ],
      },
    ]
    const filled = getTiles(createGrid(response))[0]?.filled ?? []
    expect(filled.map((each) => [each.field, each.isLast])).toEqual([
      ['Name', false],
      ['Name', true],
      ['Height', true],
      ['Weight', true],
    ])
  })

  it('marks the one box standing for a field the card writes once', () => {
    const filled = getTiles(createGrid(CARDS))[0]?.filled ?? []
    expect(filled.every((each) => each.isLast)).toBe(true)
  })

  it('draws a card cut by nothing as cut by nothing', () => {
    const withoutCardModelCards: readonly DeckCard[] = [
      { id: 'x', section: null, cardModel: null, filled: [] },
    ]
    const tile = getTiles(createGrid(withoutCardModelCards))[0]
    expect(tile?.cardModel).toBeNull()
    expect(tile?.isKnown).toBe(false)
  })

  it('remains every value of a card cut by nothing, marked as named by nothing', () => {
    const withoutCardModelCards: readonly DeckCard[] = [
      {
        id: 'x',
        section: null,
        cardModel: null,
        filled: [
          { field: 'Question', text: 'what' },
          { field: 'Answer', text: 'this' },
        ],
      },
    ]
    const filled = getTiles(createGrid(withoutCardModelCards))[0]?.filled ?? []
    expect(filled.map((each) => each.field)).toEqual(['Question', 'Answer'])
    expect(filled.map((each) => each.text)).toEqual(['what', 'this'])
    expect(filled.every((each) => !each.isDeclared)).toBe(true)
  })

  it('remains a field the card leaves out empty', () => {
    expect(getTiles(createGrid(CARDS))[1]?.filled[0]?.text).toBe('')
  })

  it('numbers the values from one, so two of a name are still two values', () => {
    const response: readonly DeckCard[] = [
      {
        id: 'x',
        section: null,
        cardModel: 'Animal',
        filled: [
          { field: 'Name', text: 'Alpaca' },
          { field: 'Name', text: 'Vicuña' },
        ],
      },
    ]
    const filled = getTiles(createGrid(response))[0]?.filled ?? []
    expect(filled.map((each) => each.at)).toEqual([1, 2, 3, 4])
  })

  it('draws no value where the card’s card model was not handed in', () => {
    const orphan: readonly DeckCard[] = [
      { id: 'x', section: null, cardModel: 'Gone', filled: [{ field: 'A', text: 'a' }] },
    ]
    const tile = getTiles(createGrid(orphan))[0]
    expect(tile?.isKnown).toBe(false)
    // No card model matches these values, so no template renders them. They stay
    // in the file, and the tile shows which card model it is waiting for.
    expect(tile?.filled).toEqual([])
    expect(tile?.cardModel).toBe('Gone')
  })

  it('says nothing of what a card is cut by: the fields tell the card models apart', () => {
    const mixed: readonly DeckCard[] = [
      ...CARDS,
      { id: 'llano', section: null, cardModel: 'Word', filled: [] },
    ]
    const displayedGrid = createGrid(mixed)
    expect(getTiles(displayedGrid).map((tile) => tile.cardModel)).toEqual([
      'Animal',
      'Animal',
      'Word',
    ])
    expect(Object.keys(getTiles(displayedGrid)[0] ?? {})).not.toContain('cut')
  })

  it('marks the one tile on its way and no other', () => {
    expect(getTiles(createGrid(CARDS, [], 'llama')).map((tile) => tile.isDragged)).toEqual([
      true,
      false,
    ])
  })

  describe('the sections of a deck', () => {
    const SECTIONS: readonly DeckSection[] = [
      { id: 'roots', name: 'Roots' },
      { id: 'leaves', name: 'Leaves' },
    ]
    const SECTIONED: readonly DeckCard[] = [
      { id: 'loose', section: null, cardModel: 'Animal', filled: [] },
      { id: 'llama', section: 'roots', cardModel: 'Animal', filled: [] },
      { id: 'yak', section: 'roots', cardModel: 'Animal', filled: [] },
    ]

    it('remains the cards before the first section in a run under no section', () => {
      const runs = createGrid(SECTIONED, SECTIONS).runs
      expect(runs[0]?.section).toBeNull()
      expect(runs[0]?.tiles.map((tile) => tile.id)).toEqual(['loose'])
    })

    it('remains one run under each section, in the order the sections were handed in', () => {
      const runs = createGrid(SECTIONED, SECTIONS).runs
      expect(runs.map((run) => run.section?.name ?? null)).toEqual([null, 'Roots', 'Leaves'])
      expect(runs.map((run) => run.section?.at ?? null)).toEqual([null, 1, 2])
    })

    it('keeps a section no card is placed under, and draws it holding none', () => {
      const runs = createGrid(SECTIONED, SECTIONS).runs
      expect(runs[2]?.section?.id).toBe('leaves')
      expect(runs[2]?.tiles).toEqual([])
    })

    it('says of each tile which section it is placed under', () => {
      const runs = createGrid(SECTIONED, SECTIONS).runs
      expect(runs[1]?.tiles.map((tile) => [tile.id, tile.section])).toEqual([
        ['llama', 'roots'],
        ['yak', 'roots'],
      ])
    })

    it('counts a tile’s place over the whole deck, and not over its run', () => {
      const runs = createGrid(SECTIONED, SECTIONS).runs
      expect(runs.flatMap((run) => run.tiles).map((tile) => tile.at)).toEqual([1, 3, 4])
    })

    // A card is added at the end of a run, so every run that cards may be added
    // to has a plus, and each plus has a position among all of them.
    it('counts each plus at its current position, and every tile against them all', () => {
      const displayedGrid = createGrid(SECTIONED, SECTIONS)
      expect(displayedGrid.runs.map((run) => run.plusAt)).toEqual([2, 5, 6])
      expect(displayedGrid.of).toBe(6)
      expect(displayedGrid.runs.flatMap((run) => run.tiles).map((tile) => tile.of)).toEqual([
        6, 6, 6,
      ])
    })

    it('remains no plus before the first section where no card remains there', () => {
      const underItem = SECTIONED.filter((card) => card.section !== null)
      expect(createGrid(underItem, SECTIONS).runs.map((run) => run.plusAt)).toEqual([null, 3, 4])
    })

    it('remains one run, holding every card, where the deck has no section', () => {
      const runs = createGrid(CARDS).runs
      expect(runs).toHaveLength(1)
      expect(runs[0]?.section).toBeNull()
    })
  })
})
