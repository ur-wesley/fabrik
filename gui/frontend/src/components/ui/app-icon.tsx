import { createUniqueId, splitProps } from 'solid-js';
import type { JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export interface AppIconProps {
  readonly class?: string;
  readonly title?: string;
}

export function AppIcon(props: AppIconProps): JSX.Element {
  const [local] = splitProps(props, ['class', 'title']);
  const uid = createUniqueId();
  const bgId = `fabrik-bg-${uid}`;
  const glowId = `fabrik-glow-${uid}`;
  const rimId = `fabrik-rim-${uid}`;
  const accentId = `fabrik-accent-${uid}`;

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 512 512"
      fill="none"
      role={local.title !== undefined ? 'img' : undefined}
      aria-label={local.title}
      aria-hidden={local.title === undefined ? 'true' : undefined}
      class={cn('size-5 shrink-0 select-none', local.class)}
    >
      <defs>
        <linearGradient id={bgId} x1="48" y1="24" x2="464" y2="488" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#4D9FFF" />
          <stop offset="48%" stop-color="#2563EB" />
          <stop offset="100%" stop-color="#1738B8" />
        </linearGradient>
        <radialGradient
          id={glowId}
          cx="0"
          cy="0"
          r="1"
          gradientUnits="userSpaceOnUse"
          gradientTransform="translate(156 108) rotate(38) scale(340 300)"
        >
          <stop offset="0%" stop-color="#93C5FD" stop-opacity="0.38" />
          <stop offset="100%" stop-color="#93C5FD" stop-opacity="0" />
        </radialGradient>
        <linearGradient id={rimId} x1="48" y1="16" x2="464" y2="496" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.4" />
          <stop offset="100%" stop-color="#93C5FD" stop-opacity="0.12" />
        </linearGradient>
        <linearGradient
          id={accentId}
          x1="286"
          y1="220"
          x2="311"
          y2="262"
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0%" stop-color="#FDE047" />
          <stop offset="100%" stop-color="#F59E0B" />
        </linearGradient>
      </defs>

      <rect x="16" y="16" width="480" height="480" rx="116" fill={`url(#${bgId})`} />
      <rect x="16" y="16" width="480" height="480" rx="116" fill={`url(#${glowId})`} />

      <polygon points="214.5,306.4 237.4,301.0 247.7,309.5 224.8,314.8" fill="#D6E7FF" />
      <polygon points="235.1,323.3 372.5,291.3 372.5,259.8 235.1,291.8" fill="#8EB7EB" />
      <polygon points="245.4,331.8 382.8,299.8 372.5,291.3 235.1,323.3" fill="#EFF6FF" />
      <polygon points="245.4,348.3 382.8,316.3 382.8,299.8 245.4,331.8" fill="#DCEBFF" />
      <polygon points="245.4,300.3 382.8,268.3 382.8,251.8 245.4,283.8" fill="#DCEBFF" />
      <polygon points="245.4,283.8 382.8,251.8 351.9,226.3 214.5,258.3" fill="#FFFFFF" />
      <polygon
        points="245.4,283.8 214.5,258.3 214.5,274.8 224.8,283.3 224.8,314.8 214.5,306.4 214.5,322.9 245.4,348.3 245.4,331.8 235.1,323.3 235.1,291.8 245.4,300.3"
        fill="#AFCBF2"
      />

      <rect x="289.6" y="247.5" width="18" height="11" rx="3.5" fill="#6F9AD6" />
      <rect x="294.1" y="176" width="9" height="48" fill="#E0F2FE" />
      <rect x="286.6" y="220" width="24" height="15" rx="5" fill={`url(#${accentId})`} />
      <path
        d="M298.6 233V238A9.5 9.5 0 1 1 289.1 247.5"
        stroke={`url(#${accentId})`}
        stroke-width="8"
        stroke-linecap="round"
      />

      <polygon points="92.6,417.6 123.5,443.1 123.5,163.4 92.6,137.9" fill="#AFCBF2" />
      <polygon
        points="131.5,430.3 174.1,420.4 174.1,193.4 409.1,138.6 409.1,103.1 131.5,167.8"
        fill="#8EB7EB"
      />
      <polygon points="174.1,420.4 184.4,428.9 184.4,201.9 174.1,193.4" fill="#6F9AD6" />
      <polygon points="184.4,201.9 419.4,147.1 409.1,138.6 174.1,193.4" fill="#EFF6FF" />
      <polygon
        points="123.5,443.1 141.8,438.8 141.8,176.3 419.4,111.6 419.4,94.4 123.5,163.4"
        fill="#DCEBFF"
      />
      <polygon
        points="184.4,428.9 202.8,424.6 202.8,214.8 419.4,164.3 419.4,147.1 184.4,201.9"
        fill="#DCEBFF"
      />
      <polygon points="123.5,163.4 419.4,94.4 388.5,68.9 92.6,137.9" fill="#FFFFFF" />

      <rect
        x="18"
        y="18"
        width="476"
        height="476"
        rx="114"
        stroke={`url(#${rimId})`}
        stroke-width="4"
      />
    </svg>
  );
}
