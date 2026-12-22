import type React from 'react'
import { AbsoluteFill, interpolate, staticFile, useCurrentFrame, useVideoConfig } from 'remotion'
import { COLORS, FONTS } from '../theme'

type LineKind = 'text' | 'item' | 'quote'

interface Page {
  readonly x: number
  readonly y: number
  readonly angle: number
  /** A far page is less sharp and moves less. */
  readonly isFar: boolean
  readonly title: string
  readonly lines: readonly (readonly [LineKind, string])[]
}

const PAGES: readonly Page[] = [
  {
    x: -250,
    y: 300,
    angle: 5,
    isFar: true,
    title: 'Free energy',
    lines: [
      ['text', 'What is left of the energy once the disorder has taken its share.'],
      ['item', 'Gibbs: at fixed pressure'],
      ['item', 'Helmholtz: at fixed volume'],
      ['quote', 'Work is what the disorder leaves over.'],
      ['text', 'Compare with the second law.'],
    ],
  },
  {
    x: 1640,
    y: 250,
    angle: -5,
    isFar: true,
    title: 'Entropy of mixing',
    lines: [
      ['text', 'Two gases, one wall. Take the wall away and the count of arrangements jumps.'],
      ['item', 'the same gas on both sides: nothing changes'],
      ['item', 'two different gases: it cannot be undone'],
    ],
  },
  {
    x: -130,
    y: -250,
    angle: -8,
    isFar: false,
    title: "Maxwell's demon",
    lines: [
      ['text', 'A door, two rooms, and someone who watches each molecule.'],
      ['item', 'fast ones go left'],
      ['item', 'slow ones go right'],
      ['quote', 'The demon has to remember what it saw.'],
      ['text', 'And one day it has to forget. That is where the bill comes.'],
    ],
  },
  {
    x: 1500,
    y: -270,
    angle: 7,
    isFar: false,
    title: 'The second law',
    lines: [
      ['text', 'Heat does not go from cold to hot by itself.'],
      ['quote', 'There are far more ways to be mixed than to be sorted.'],
      ['item', 'Clausius, 1865'],
      ['item', 'Boltzmann, 1877'],
      ['text', 'Read again before the lecture.'],
    ],
  },
  {
    x: -170,
    y: 745,
    angle: 6,
    isFar: false,
    title: 'Lecture 4',
    lines: [
      ['text', 'Ask: why does the count need a logarithm?'],
      ['item', 'two boxes multiply their ways'],
      ['item', 'the logarithm turns that into a sum'],
      ['text', 'Then the coin example.'],
    ],
  },
  {
    x: 1530,
    y: 735,
    angle: -7,
    isFar: false,
    title: 'Shannon entropy',
    lines: [
      ['text', 'The average number of yes-or-no questions a message leaves open.'],
      ['item', 'a fair coin leaves one'],
      ['item', 'a loaded coin leaves less'],
    ],
  },
]

/** A desk with pages of notes at its edges, which drift slowly; the middle stays clear for the scenes. */
export const Backdrop: React.FC = () => {
  const frame = useCurrentFrame()
  const { durationInFrames } = useVideoConfig()
  const drift = interpolate(frame, [0, durationInFrames], [0, 1])

  return (
    <AbsoluteFill
      style={{
        background: `linear-gradient(120deg, ${COLORS.desk}, ${COLORS.deskShade})`,
        overflow: 'hidden',
        fontFamily: FONTS.sans,
      }}
    >
      {PAGES.map((page) => (
        <NotePage key={page.title} page={page} drift={drift} />
      ))}
      <AbsoluteFill
        style={{
          background:
            'radial-gradient(ellipse 44% 62% at 50% 52%, rgba(188, 202, 185, 0.85) 45%, rgba(188, 202, 185, 0) 100%)',
        }}
      />
      <AbsoluteFill
        style={{
          backgroundImage: `url(${staticFile('paper.png')})`,
          backgroundSize: '512px 512px',
          opacity: 0.3,
        }}
      />
    </AbsoluteFill>
  )
}

const NotePage: React.FC<{ readonly page: Page; readonly drift: number }> = ({ page, drift }) => {
  const moved = (drift - 0.5) * (page.isFar ? 24 : 56)
  return (
    <div
      style={{
        position: 'absolute',
        left: page.x,
        top: page.y,
        width: 540,
        height: 700,
        boxSizing: 'border-box',
        padding: '50px 52px',
        borderRadius: 10,
        backgroundColor: page.isFar ? '#E6E3D3' : '#F1ECDD',
        color: '#8C8576',
        fontSize: 23,
        lineHeight: 1.45,
        boxShadow: '0 30px 64px rgba(42, 52, 40, 0.24), 0 4px 12px rgba(42, 52, 40, 0.12)',
        filter: `blur(${page.isFar ? 3.4 : 1.4}px)`,
        transform: `translateY(${-moved}px) rotate(${page.angle + (drift - 0.5) * 1.2}deg)`,
      }}
    >
      <div style={{ marginBottom: 18, fontSize: 36, fontWeight: 700, letterSpacing: '-0.02em', color: '#6E675A' }}>
        {page.title}
      </div>
      {page.lines.map(([kind, text]) => (
        <div
          key={text}
          style={{
            margin: kind === 'item' ? '7px 0' : '14px 0',
            ...(kind === 'quote' && {
              padding: '10px 16px',
              borderRadius: 8,
              backgroundColor: COLORS.terracottaSoft,
              fontStyle: 'italic',
            }),
          }}
        >
          {kind === 'item' ? `•  ${text}` : text}
        </div>
      ))}
    </div>
  )
}
