import type React from 'react'
import { Audio, Sequence, interpolate, staticFile } from 'remotion'
import { FPS } from '../theme'
import { END, OUTRO, getMark, getMarks } from './tour'

const [listen, listenAgain] = [getMark('listen'), getMark('listen', 1)]
const [heard, heardAgain] = [getMark('heard'), getMark('heard', 1)]
const [sent, sentAgain] = [getMark('sent'), getMark('sent', 1)]

/** When the agent makes the note and adds the lines, after a request is sent. */
const NOTE_AFTER = 0.75
const ROWS_AFTER = [0.72, 1.38, 2.04] as const

const clamp = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const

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
  const whole = interpolate(time, [0, 0.5, END + OUTRO - 1.8, END + OUTRO], [0, 1, 1, 0], clamp)
  return whole * (0.34 - speech * 0.24)
}

const Sound: React.FC<{ at: number; file: string; volume: number }> = ({ at, file, volume }) => (
  <Sequence from={Math.round(at * FPS)}>
    <Audio src={staticFile(`phone/${file}`)} volume={volume} />
  </Sequence>
)

/** The voice, the music and the taps of the tour. */
export const TourSounds: React.FC = () => (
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
