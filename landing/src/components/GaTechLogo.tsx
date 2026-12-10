interface GaTechLogoProps {
  size?: number
  showWordmark?: boolean
  showAccentDot?: boolean
  showProBadge?: boolean
  className?: string
}

export function GaTechLogo({
  size = 28,
  showWordmark = true,
  showAccentDot = false,
  showProBadge = false,
  className = '',
}: GaTechLogoProps) {
  return (
    <span className={`inline-flex items-center gap-2.5 select-none ${className}`}>
      <svg
        width={size}
        height={size}
        viewBox="0 0 64 64"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        aria-hidden="true"
      >
        <path
          d="M44 10H22L10 30L18.5 44"
          stroke="currentColor"
          strokeWidth="5.5"
          strokeLinecap="square"
          strokeLinejoin="miter"
        />
        <path
          d="M36 28H51L42.5 43"
          stroke="currentColor"
          strokeWidth="5.5"
          strokeLinecap="square"
          strokeLinejoin="miter"
        />
        <path
          d="M14 54L31 24L48 54"
          stroke="currentColor"
          strokeWidth="5.5"
          strokeLinecap="square"
          strokeLinejoin="miter"
        />
        <path d="M23.5 43H41.5" stroke="currentColor" strokeWidth="5.5" strokeLinecap="square" />
        {showAccentDot && <circle cx="46.5" cy="18.5" r="3.4" fill="#9896FF" />}
      </svg>
      {showWordmark && <span className="font-semibold tracking-tight text-current">GA Tech</span>}
      {showProBadge && (
        <span className="rounded-full border border-[#9896FF]/40 bg-[#9896FF]/10 px-1.5 py-0.5 text-[10px] font-semibold tracking-wider text-[#9896FF]">
          PRO
        </span>
      )}
    </span>
  )
}
