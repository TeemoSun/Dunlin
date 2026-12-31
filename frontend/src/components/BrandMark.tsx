interface BrandMarkProps {
  size?: number;
  className?: string;
  title?: string;
}

/**
 * Tideline's signature mark: a 76% ring with a gap and a centre dot. It is
 * reserved for the brand and for session/connection state.
 */
export function BrandMark({ size, className, title }: BrandMarkProps) {
  return (
    <svg
      className={['brand-mark', className].filter(Boolean).join(' ')}
      viewBox="0 0 28 28"
      width={size}
      height={size}
      role={title ? 'img' : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : 'true'}
      focusable="false"
    >
      {title ? <title>{title}</title> : null}
      <circle
        cx="14"
        cy="14"
        r="8.6"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.75"
        strokeLinecap="round"
        strokeDasharray="41.2 12.84"
        transform="rotate(-58 14 14)"
      />
      <circle cx="14" cy="14" r="2.35" fill="currentColor" />
    </svg>
  );
}
