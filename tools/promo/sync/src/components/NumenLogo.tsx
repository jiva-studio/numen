import React from 'react'
import { COLORS } from '../theme'

interface NumenLogoProps {
  size?: number
  ringProgress?: number
}

/** Official Numen vector mark (from apps/landing/public/favicon.svg) with expanding circular terracotta ring. */
export const NumenLogo: React.FC<NumenLogoProps> = ({ size = 128, ringProgress = 0 }) => {
  const ringScale = 0.95 + ringProgress * 0.95
  const ringOpacity = ringProgress > 0 ? Math.max(0, 1 - ringProgress) * 0.85 : 0

  return (
    <div
      style={{
        position: 'relative',
        width: size,
        height: size,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      {/* Matching rounded-square squircle aura with soft terracotta background fill */}
      {ringProgress > 0 && (
        <div
          style={{
            position: 'absolute',
            width: size,
            height: size,
            borderRadius: size * 0.22,
            backgroundColor: 'rgba(168, 84, 36, 0.14)',
            border: `2px solid rgba(168, 84, 36, 0.28)`,
            transform: `scale(${ringScale})`,
            opacity: ringOpacity,
            pointerEvents: 'none',
          }}
        />
      )}

      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 128 128"
        width={size}
        height={size}
        style={{
          filter: 'drop-shadow(0 20px 38px rgba(25, 27, 30, 0.24))',
          display: 'block',
        }}
      >
        <rect width="128" height="128" rx="28" fill="#191b1e" />
        <path
          transform="translate(-0.247 101.278) scale(1.44731)"
          d="M69.72 -7.28Q67.15 -5.57 64.17 -3.69Q61.19 -1.81 58.11 -0.51Q55.02 0.78 52.05 0.78Q47.02 0.78 48.01 -4.35Q48.34 -6.01 48.97 -7.64Q49.61 -9.28 50.26 -10.89Q52.22 -15.92 54.26 -20.92Q56.31 -25.93 58.26 -30.96Q58.67 -32.03 59 -33.13Q59.34 -34.23 59.56 -35.35Q60.5 -40.19 58.33 -42.46Q56.15 -44.73 51.47 -44.73Q48.15 -44.73 45.66 -43.12Q43.17 -41.5 41.3 -38.92Q39.43 -36.33 38.09 -33.45Q36.75 -30.57 35.71 -27.98L28.95 -10.79Q28.76 -10.3 28.67 -9.81Q28.39 -8.4 28.98 -7.28Q29.57 -6.15 31.08 -6.15Q31.76 -6.15 32.43 -6.32Q33.1 -6.49 33.78 -6.74Q31.74 -5.52 28.81 -3.66Q25.89 -1.81 22.92 -0.34Q19.95 1.12 17.75 1.12Q16.04 1.12 15.53 0.12Q15.01 -0.88 15.32 -2.44Q15.47 -3.22 15.74 -4Q16.02 -4.79 16.31 -5.52Q19.46 -13.72 22.86 -21.87Q26.25 -30.03 29.4 -38.23Q29.67 -38.87 29.87 -39.5Q30.07 -40.14 30.19 -40.77Q30.67 -43.26 29.45 -44.26Q28.23 -45.26 25.89 -45.26Q24.67 -45.26 23.4 -45.02Q22.13 -44.78 20.93 -44.38Q23.7 -45.31 25.75 -46.7Q27.81 -48.1 29.7 -49.44Q31.6 -50.78 33.93 -51.71Q36.26 -52.64 39.58 -52.64Q44.36 -52.64 43.45 -47.95Q43.23 -46.83 42.79 -45.68Q42.35 -44.53 41.84 -43.41Q45.13 -45.51 49.08 -47.53Q53.04 -49.56 57.11 -50.88Q61.17 -52.2 64.83 -52.2Q68.79 -52.2 71.5 -49.95Q74.21 -47.71 73.38 -43.41Q73.18 -42.38 72.78 -41.31L62.29 -14.75Q61.97 -13.87 61.68 -13.01Q61.4 -12.16 61.23 -11.28Q60.3 -6.49 65.28 -6.49Q66.35 -6.49 67.47 -6.71Q68.58 -6.93 69.72 -7.28Z"
          fill="#efe9f7"
        />
      </svg>
    </div>
  )
}
