import type React from 'react'
import {
  AbsoluteFill,
  Easing,
  Freeze,
  OffthreadVideo,
  interpolate,
  spring,
  staticFile,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion'
import type { LucideIcon } from 'lucide-react'
import { COLORS, FONTS, FPS } from '../theme'
import { Headline } from './Headline'
import { Pointer, getPointerPlace, type PointerTrack } from './Pointer'

export interface Rect {
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

interface TabSpec {
  readonly icon: LucideIcon
  readonly label: string
}

export interface PanelSpec {
  /** The whole panel in the recording. */
  readonly panel: Rect
  /** The part of it that is shown once it has left the window. */
  readonly source: Rect
  /** Where it comes to rest on the desk. */
  readonly target: Rect
  readonly tab: TabSpec
  /** A move of the shown part to another top in the recording, between two frames of the scene. */
  readonly pan?: { readonly from: number; readonly to: number; readonly y: number }
  /** Whether the card gives a small jump when a click changes what it shows. */
  readonly isLiftedByClicks?: boolean
}

/** A recording of the window and how a scene plays it. */
export interface WindowSpec {
  readonly video: string
  readonly track: PointerTrack
  readonly label: string
  readonly headline: string
  readonly frames: number
  /** The frame of the scene and the time of the recording it shows, in milliseconds: the waits are cut. */
  readonly times: readonly (readonly [number, number])[]
  /** The frames of typing, when the pointer is out of the way of the text. */
  readonly typing?: readonly [number, number]
}

export interface SceneSpec extends WindowSpec {
  /** The panels that leave the window. */
  readonly panels: readonly PanelSpec[]
}

export const RECORDING = { width: 2560, height: 1440 }
const WINDOW: Rect = { x: 310, y: 236, width: 1300, height: 731 }
/** Where the window lies once its panels have left it. */
const WINDOW_BEHIND: Rect = { x: 350, y: 222, width: 1220, height: 686 }
/** The bottom of the title bar in the recording. */
export const PANELS_TOP = 62

const OUTLINED_FROM = 46
const APART_FROM = 70
const POINTER_FROM = 88
/** How far from the border of two panels the pointer passes from one card to the other, in the recording. */
const CROSSING = 120

const CLAMP = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

export const getTime = (times: WindowSpec['times'], frame: number): number =>
  interpolate(frame, times.map(([at]) => at), times.map(([, time]) => time), CLAMP)

/** The frame at which the scene reaches a time of the recording. */
export const getFrameAt = (times: WindowSpec['times'], time: number): number =>
  interpolate(time, times.map(([, at]) => at), times.map(([frame]) => frame), {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'extend',
  })

/** The frames since the last click, negative before the first one. */
export const getSinceClick = ({ track, times }: WindowSpec, frame: number): number => {
  const last = track.clicks
    .map((click) => getFrameAt(times, click))
    .filter((at) => at <= frame + 5)
    .at(-1)
  return last === undefined ? -100 : frame - last
}

/** How much of the pointer is seen: it comes in after the window and goes away for typing. */
export const getPointerShown = ({ typing, frames }: WindowSpec, frame: number): number => {
  const [from, to] = typing ?? [frames, frames + 20]
  return (
    interpolate(frame, [POINTER_FROM, POINTER_FROM + 12], [0, 1], CLAMP) *
    interpolate(frame, [from, from + 10, to, to + 8], [1, 0, 0, 1], CLAMP)
  )
}

const placeInWindow = (part: Rect): Rect => {
  const scale = WINDOW.width / RECORDING.width
  return {
    x: WINDOW.x + part.x * scale,
    y: WINDOW.y + part.y * scale,
    width: part.width * scale,
    height: part.height * scale,
  }
}

const mix = (from: Rect, to: Rect, share: number): Rect => ({
  x: from.x + (to.x - from.x) * share,
  y: from.y + (to.y - from.y) * share,
  width: from.width + (to.width - from.width) * share,
  height: from.height + (to.height - from.height) * share,
})

/** The panels of the window leave it as cards with tabs, and the recording plays on in them. */
export const PanelScene: React.FC<{ readonly spec: SceneSpec }> = ({ spec }) => {
  const { video, track, times, panels, frames } = spec
  const frame = useCurrentFrame()
  const { fps } = useVideoConfig()
  const time = getTime(times, frame)

  const intro = spring({ frame: frame - 4, fps, config: { damping: 20, stiffness: 95 } })
  const outlined = interpolate(frame, [OUTLINED_FROM, OUTLINED_FROM + 10], [0, 1], CLAMP)
  const exit = interpolate(frame, [frames - 18, frames], [1, 0], CLAMP)

  const sinceClick = getSinceClick(spec, frame)
  const lift = interpolate(sinceClick, [4, 16, 44], [0, 1, 0], CLAMP)

  const cards = panels.map((panel, index) => {
    const apart = spring({
      frame: frame - APART_FROM - index * 6,
      fps,
      config: { damping: 24, stiffness: 70 },
    })
    const top = panel.pan
      ? interpolate(frame, [panel.pan.from, panel.pan.to], [panel.source.y, panel.pan.y], {
          ...CLAMP,
          easing: Easing.inOut(Easing.cubic),
        })
      : panel.source.y
    const place = mix(placeInWindow(panel.panel), panel.target, apart)
    const jump = panel.isLiftedByClicks ? lift : 0
    return {
      panel,
      source: mix(panel.panel, { ...panel.source, y: top }, apart),
      place: { ...place, y: place.y - jump * 8 },
      raised: apart + jump * 0.5,
    }
  })

  const pointer = getPointerPlace(track, time)
  const onDesk = cards.map(({ source, place }) => ({
    x: place.x + ((pointer.x - source.x) / source.width) * place.width,
    y: place.y + ((pointer.y - source.y) / source.height) * place.height,
    bottom: place.y + place.height,
    top: place.y,
    left: place.x,
  }))
  const [first, second = first] = onDesk
  if (first === undefined || second === undefined) throw new Error('the scene has no panels')
  const border = panels[1]?.panel.x ?? RECORDING.width
  const crossed = interpolate(pointer.x, [border - CROSSING, border + CROSSING], [0, 1], CLAMP)
  const pointerY = first.y + (second.y - first.y) * crossed
  const near = crossed < 0.5 ? first : second
  const pointerInside =
    interpolate(
      pointerY,
      [near.top - 40, near.top, near.bottom, near.bottom + 40],
      [0, 1, 1, 0],
      CLAMP,
    ) * interpolate(first.x, [first.left - 40, first.left], [0, 1], CLAMP)

  return (
    <AbsoluteFill style={{ opacity: exit, fontFamily: FONTS.sans }}>
      <Headline label={spec.label} text={spec.headline} shown={intro} />
      <div
        style={{
          position: 'absolute',
          inset: 0,
          opacity: intro,
          transform: `translateY(${(1 - intro) * 44}px)`,
        }}
      >
        <Piece
          video={video}
          source={{ x: 0, y: 0, ...RECORDING }}
          place={mix(
            WINDOW,
            WINDOW_BEHIND,
            spring({ frame: frame - APART_FROM, fps, config: { damping: 24, stiffness: 70 } }),
          )}
          time={time}
          raised={1}
        >
          <AbsoluteFill
            style={{ backgroundColor: 'rgba(188, 202, 185, 1)', opacity: outlined * 0.45 }}
          />
          <EmptyPanels panels={panels} opacity={outlined} />
        </Piece>
        {cards.map(({ panel, source, place, raised }) => (
          <Piece
            key={panel.tab.label}
            video={video}
            source={source}
            place={place}
            time={time}
            raised={raised}
            outlined={outlined}
            tab={panel.tab}
          />
        ))}
        <Pointer
          x={first.x + (second.x - first.x) * crossed}
          y={pointerY}
          sinceClick={sinceClick}
          opacity={pointerInside * getPointerShown(spec, frame)}
        />
      </div>
    </AbsoluteFill>
  )
}

/** The gap around the empty places. */
const GAP = 14

/** The empty places the panels leave in the window; each covers the tab of its panel too. */
const EmptyPanels: React.FC<{ readonly panels: readonly PanelSpec[]; readonly opacity: number }> = ({
  panels,
  opacity,
}) => (
  <>
    {panels.map(({ panel }) => (
      <div
        key={panel.x}
        style={{
          position: 'absolute',
          left: `${(panel.x / RECORDING.width) * 100}%`,
          top: `${(panel.y / RECORDING.height) * 100}%`,
          width: `${(panel.width / RECORDING.width) * 100 + 0.1}%`,
          bottom: 0,
          boxSizing: 'border-box',
          padding: GAP / 2,
          backgroundColor: '#DDE3D5',
          opacity,
        }}
      >
        <div
          style={{
            height: '100%',
            borderRadius: 10,
            backgroundColor: '#CBD5C5',
            boxShadow: 'inset 0 2px 8px rgba(42, 52, 40, 0.12)',
          }}
        />
      </div>
    ))}
  </>
)

interface PieceProps {
  readonly video: string
  readonly source: Rect
  readonly place: Rect
  readonly time: number
  /** How high the piece lies over the desk: 0 is flat in the window. */
  readonly raised: number
  /** How strong the outline is that marks the piece before it leaves the window. */
  readonly outlined?: number
  /** The tab that stands out of the top of the piece once it is raised. */
  readonly tab?: TabSpec
  readonly children?: React.ReactNode
}

/** A part of the recording as a card at a place on the desk. */
export const Piece: React.FC<PieceProps> = ({ video, source, place, time, raised, outlined = 0, tab, children }) => {
  const scaleX = place.width / source.width
  const scaleY = place.height / source.height
  const risen = Math.min(raised, 1)
  const tabRisen = interpolate(risen, [0.45, 1], [0, 1], CLAMP)
  const radius = 13 + 7 * risen
  return (
    <div
      style={{
        position: 'absolute',
        left: place.x,
        top: place.y,
        width: place.width,
        height: place.height,
        filter: `drop-shadow(0 ${26 * raised}px ${30 * raised}px rgba(42, 52, 40, ${0.24 * risen})) drop-shadow(0 ${4 * raised}px ${7 * raised}px rgba(42, 52, 40, ${0.14 * risen}))`,
      }}
    >
      {tab !== undefined && <Tab {...tab} risen={tabRisen} />}
      <div
        style={{
          position: 'absolute',
          inset: 0,
          overflow: 'hidden',
          borderRadius: `${tab === undefined ? radius : radius * (1 - tabRisen)}px ${radius}px ${radius}px ${radius}px`,
        }}
      >
        <Freeze frame={Math.round((time / 1000) * FPS)}>
          <OffthreadVideo
            muted
            src={staticFile(`home/${video}.mp4`)}
            style={{
              position: 'absolute',
              left: -source.x * scaleX,
              top: -source.y * scaleY,
              width: RECORDING.width * scaleX,
              height: RECORDING.height * scaleY,
              objectFit: 'fill',
            }}
          />
        </Freeze>
        {children}
      </div>
      <div
        style={{
          position: 'absolute',
          inset: 0,
          borderRadius: radius,
          boxShadow: `inset 0 0 0 2px #CDAF97`,
          opacity: outlined * interpolate(risen, [0, 0.7], [1, 0], CLAMP),
        }}
      />
    </div>
  )
}

const TAB_HEIGHT = 42

const Tab: React.FC<TabSpec & { readonly risen: number }> = ({ icon: TabIcon, label, risen }) => (
  <div
    style={{
      position: 'absolute',
      left: 0,
      top: -TAB_HEIGHT * risen,
      height: TAB_HEIGHT + 2,
      boxSizing: 'border-box',
      display: 'flex',
      alignItems: 'center',
      gap: 9,
      padding: '0 22px 0 18px',
      borderRadius: '14px 14px 0 0',
      backgroundColor: '#F7EEE1',
      fontSize: 19,
      fontWeight: 700,
      letterSpacing: '-0.01em',
      color: COLORS.ink,
      opacity: risen > 0 ? 1 : 0,
    }}
  >
    <TabIcon size={20} color={COLORS.terracotta} />
    {label}
  </div>
)
