import type React from 'react'
import { Check, FileText, type LucideIcon } from 'lucide-react'
import { COLORS } from '../theme'

interface DeviceCardProps {
  readonly width: number
  readonly icon: LucideIcon
  readonly device: string
  readonly notes: readonly string[]
  /** How far the last note has come onto the device, from 0 to 1. */
  readonly arrived: number
}

/** A device as a card with its notes: every device has the same card. */
export const DeviceCard: React.FC<DeviceCardProps> = ({
  width,
  icon: DeviceIcon,
  device,
  notes,
  arrived,
}) => (
  <div
    style={{
      width,
      boxSizing: 'border-box',
      overflow: 'hidden',
      borderRadius: 24,
      backgroundColor: COLORS.paperElevated,
      border: `1.5px solid ${COLORS.paperBorder}`,
      boxShadow: `0 0 0 1.5px rgba(46, 125, 79, ${arrived * 0.35}), 0 20px 50px rgba(34, 30, 27, 0.08), 0 2px 8px rgba(34, 30, 27, 0.04)`,
    }}
  >
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 12,
        padding: '18px 28px',
        marginBottom: 12,
        backgroundColor: COLORS.cardHeader,
        fontSize: 17,
        fontWeight: 700,
        color: COLORS.inkSoft,
      }}
    >
      <DeviceIcon size={24} color={COLORS.inkSoft} />
      <span style={{ letterSpacing: '0.09em', textTransform: 'uppercase' }}>{device}</span>
      <span
        style={{
          marginLeft: 'auto',
          display: 'inline-flex',
          alignItems: 'center',
          gap: 6,
          color: COLORS.syncedGreen,
          opacity: arrived,
        }}
      >
        <Check size={18} strokeWidth={3} />
        Synced
      </span>
    </div>
    {notes.map((note, index) => {
      const shown = index === notes.length - 1 ? arrived : 1
      return (
        <div
          key={note}
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 14,
            height: 50,
            padding: '0 28px',
            whiteSpace: 'nowrap',
            fontSize: 21,
            fontWeight: 600,
            color: COLORS.ink,
            opacity: shown,
            transform: `translateX(${(1 - shown) * -28}px)`,
          }}
        >
          <FileText size={24} color={COLORS.terracotta} style={{ flexShrink: 0 }} />
          {note}
        </div>
      )
    })}
    <div style={{ height: 16 }} />
  </div>
)
