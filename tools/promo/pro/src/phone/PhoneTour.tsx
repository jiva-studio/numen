import type React from 'react'
import {
  AbsoluteFill,
  Audio,
  OffthreadVideo,
  Sequence,
  interpolate,
  staticFile,
  useCurrentFrame,
} from 'remotion'
import { Title } from '../home/Title'
import { FPS } from '../theme'
import tour from './tour.json'

export const PHONE_WIDTH = 1080
export const PHONE_HEIGHT = 1920

const PAPER = '#FAF4E8'

const OUTRO = 2.7
const CROSSING = 0.45

interface Mark {
  readonly name: string
  readonly at: number
}

const marks: readonly Mark[] = tour.marks
const getMarks = (name: string) => marks.filter((mark) => mark.name === name)
const getMark = (name: string, index = 0): Mark => {
  const mark = getMarks(name).at(index)
  if (!mark) throw new Error(`no mark ${name} ${index}`)
  return mark
}

const [listen, listenAgain] = [getMark('listen'), getMark('listen', 1)]
const [heard, heardAgain] = [getMark('heard'), getMark('heard', 1)]
const [sent, sentAgain] = [getMark('sent'), getMark('sent', 1)]
const end = getMark('end')

export const TOUR_FRAMES = Math.round((end.at + OUTRO) * FPS)

/** When the agent makes the note and adds the lines, after a request is sent. */
const NOTE_AFTER = 0.75
const ROWS_AFTER = [0.72, 1.38, 2.04] as const

const clamp = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

const Screen: React.FC = () => (
  <OffthreadVideo
    src={staticFile('phone/screen.mp4')}
    style={{ width: PHONE_WIDTH, height: PHONE_HEIGHT, objectFit: 'cover' }}
    muted
  />
)

const Outro: React.FC = () => {
  const frame = useCurrentFrame()
  return (
    <AbsoluteFill
      style={{ background: PAPER, opacity: interpolate(frame, [0, CROSSING * FPS], [0, 1], clamp) }}
    >
      <Title frame={frame - 8} line="Turn information into knowledge." address="numen.md" />
    </AbsoluteFill>
  )
}

const VOICE_AFTER = 0.25

const getMusicVolume = (frame: number): number => {
  const time = frame / FPS
  const quiet = [
    [listen.at, heard.at],
    [listenAgain.at, heardAgain.at],
  ].map(([from = 0, to = 0]) =>
    interpolate(time, [from - 0.35, from + 0.1, to, to + 0.6], [0, 1, 1, 0], clamp),
  )
  const speech = Math.max(...quiet)
  const whole = interpolate(
    time,
    [0, 0.5, end.at + OUTRO - 1.8, end.at + OUTRO],
    [0, 1, 1, 0],
    clamp,
  )
  return whole * (0.34 - speech * 0.24)
}

const Sound: React.FC<{ at: number; file: string; volume: number }> = ({ at, file, volume }) => (
  <Sequence from={Math.round(at * FPS)}>
    <Audio src={staticFile(`phone/${file}`)} volume={volume} />
  </Sequence>
)

const Sounds: React.FC = () => (
  <>
    <Audio src={staticFile('audio/bgm-source.mp3')} startFrom={16 * FPS} volume={getMusicVolume} />
    <Sound at={listen.at + VOICE_AFTER} file="voice-plan.mp3" volume={1} />
    <Sound at={listenAgain.at + VOICE_AFTER} file="voice-breakfast.mp3" volume={1} />
    {getMarks('tap').map(({ at }) => (
      <Sound key={at} at={at + 0.03} file="tap.wav" volume={0.3} />
    ))}
    {[listen, listenAgain].map(({ at }) => (
      <Sound key={at} at={at - 0.06} file="rec-on.wav" volume={0.16} />
    ))}
    {[heard, heardAgain].map(({ at }) => (
      <Sound key={at} at={at} file="rec-off.wav" volume={0.13} />
    ))}
    <Sound at={sent.at + NOTE_AFTER} file="note.wav" volume={0.26} />
    {ROWS_AFTER.map((after, index) => (
      <Sound key={after} at={sentAgain.at + after} file={`row${index + 1}.wav`} volume={0.2} />
    ))}
  </>
)

/** The tour of the phone for Google Play: upright. */
export const PhoneTour: React.FC = () => (
  <AbsoluteFill style={{ background: PAPER }}>
    <Screen />
    <Sequence from={Math.round((end.at - 0.05) * FPS)}>
      <Outro />
    </Sequence>
    <Sounds />
  </AbsoluteFill>
)
