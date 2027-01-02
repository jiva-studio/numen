import type React from 'react'
import {
  AbsoluteFill,
  Easing,
  interpolate,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import { AudioLines, BookOpen, FileText, type LucideIcon } from 'lucide-react'
import { COLORS, FONTS } from '../theme'
import { Title } from './Title'

export const HOOK_FRAMES = 520

const GATHER_FROM = 338
const GATHERED_AT = 384
const TITLE_FROM = 370

const CARD_WIDTH = 500

interface Pile {
  readonly icon: LucideIcon
  readonly name: string
  readonly files: readonly string[]
  readonly from: number
  readonly x: number
  readonly y: number
  readonly angle: number
}

const PILES: readonly Pile[] = [
  {
    icon: BookOpen,
    name: 'Books',
    files: ['Thermodynamics & Information', 'Feynman Lectures, Vol. I', 'Boltzmann 1877'],
    from: 8,
    x: -590,
    y: -130,
    angle: -5,
  },
  {
    icon: AudioLines,
    name: 'Lectures',
    files: ['Lecture 3: Heat engines', 'Lecture 4: Entropy', 'Lecture 5: Information'],
    from: 82,
    x: 0,
    y: -200,
    angle: 2.5,
  },
  {
    icon: FileText,
    name: 'Notes',
    files: ['Entropy', "Maxwell's demon", 'The second law'],
    from: 144,
    x: 590,
    y: -110,
    angle: 5,
  },
]

const PLEX_PILES: readonly Pile[] = [
  { ...PILES[0], name: 'Sources', files: ['Boltzmann 1877', 'Shannon 1948', 'Landauer 1961'] },
  { ...PILES[1], name: 'Topics', files: ['Thermodynamics', 'Information theory', 'Heat engines'], from: 30 },
  { ...PILES[2], from: 54 },
]

const CLAMP = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

/** Books, lectures and notes lie apart on the desk, then come together into Numen. */
export const HookScene: React.FC<{ readonly isPlex?: boolean }> = ({ isPlex = false }) => {
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const gatherFrom = isPlex ? 212 : GATHER_FROM
  const frames = isPlex ? 230 : HOOK_FRAMES
  const headline = spring({ frame: frame - (isPlex ? 60 : 206), fps, config: { damping: 18, stiffness: 120 } })
  const gathered = interpolate(frame, [gatherFrom, isPlex ? 235 : GATHERED_AT], [0, 1], {
    ...CLAMP,
    easing: Easing.in((at) => Easing.cubic(at)),
  })
  const exit = interpolate(frame, [frames - 18, frames], [1, 0], CLAMP)

  return (
    <AbsoluteFill style={{ opacity: exit, fontFamily: FONTS.sans }}>
      {(isPlex ? PLEX_PILES : PILES).map((pile) => {
        const enter = spring({
          frame: frame - pile.from,
          fps,
          config: { damping: 17, stiffness: 100 },
        })
        const apart = 1 - gathered
        return (
          <div
            key={pile.name}
            style={{
              position: 'absolute',
              left: '50%',
              top: '50%',
              width: CARD_WIDTH,
              opacity: enter * interpolate(gathered, [0.55, 1], [1, 0], CLAMP),
              transform: `translate(-50%, -50%) translate(${pile.x * apart}px, ${pile.y * apart - gathered * 90 + (1 - enter) * 60}px) rotate(${pile.angle * apart}deg) scale(${1 - gathered * 0.7})`,
            }}
          >
            <PileCard pile={pile} />
          </div>
        )
      })}
      <div
        style={{
          position: 'absolute',
          left: 0,
          right: 0,
          bottom: 190,
          textAlign: 'center',
          fontSize: 72,
          fontWeight: 700,
          letterSpacing: '-0.03em',
          color: COLORS.ink,
          opacity: headline * interpolate(frame, [gatherFrom, gatherFrom + 16], [1, 0], CLAMP),
          transform: `translateY(${(1 - headline) * 24}px)`,
        }}
      >
        {isPlex ? 'Where did you put that idea?' : 'What you learn is scattered.'}
      </div>
      {frame >= TITLE_FROM && (
        <Title frame={frame - TITLE_FROM} line="Books, lectures and notes in one place." />
      )}
    </AbsoluteFill>
  )
}

const PileCard: React.FC<{ readonly pile: Pile }> = ({ pile: { icon: PileIcon, name, files } }) => (
  <div
    style={{
      overflow: 'hidden',
      borderRadius: 24,
      backgroundColor: COLORS.paperElevated,
      boxShadow: `0 0 0 1.5px ${COLORS.paperBorder}, 0 28px 60px rgba(42, 52, 40, 0.2)`,
    }}
  >
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 14,
        padding: '20px 30px',
        backgroundColor: COLORS.cardHeader,
        fontSize: 26,
        fontWeight: 700,
        color: COLORS.inkSoft,
      }}
    >
      <PileIcon size={30} />
      {name}
    </div>
    <div style={{ padding: '16px 30px 22px' }}>
      {files.map((file) => (
        <div
          key={file}
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 14,
            height: 62,
            whiteSpace: 'nowrap',
            fontSize: 25,
            fontWeight: 600,
            color: COLORS.ink,
          }}
        >
          <PileIcon size={26} color={COLORS.terracotta} style={{ flexShrink: 0 }} />
          {file}
        </div>
      ))}
    </div>
  </div>
)
