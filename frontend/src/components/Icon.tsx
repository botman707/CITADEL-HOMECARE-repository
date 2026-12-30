import type { ReactNode } from 'react'

export type IconName =
  | 'arrow'
  | 'calendar'
  | 'care'
  | 'chevron'
  | 'clock'
  | 'facebook'
  | 'heart'
  | 'home'
  | 'linkedin'
  | 'lock'
  | 'mail'
  | 'menu'
  | 'moon'
  | 'phone'
  | 'pound'
  | 'shield'
  | 'sun'
  | 'therapy'
  | 'twitter-x'
  | 'users'
  | 'whatsapp'
  | 'x'

export function Icon({ name, size = 20 }: { name: IconName; size?: number }) {
  const shared = {
    width: size,
    height: size,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.8,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true as const,
  }
  const paths: Record<IconName, ReactNode> = {
    arrow: <><path d="M5 12h14" /><path d="m12 5 7 7-7 7" /></>,
    calendar: <><rect x="3" y="5" width="18" height="16" rx="2" /><path d="M16 3v4M8 3v4M3 11h18" /></>,
    care: <><path d="M12 21s-8-4.5-8-11a4.5 4.5 0 0 1 8-2.8A4.5 4.5 0 0 1 20 10c0 6.5-8 11-8 11Z" /><path d="M8 12h8M12 8v8" /></>,
    chevron: <path d="m7 10 5 5 5-5" />,
    clock: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
    facebook: <path d="M14.2 21v-7.2h2.4l.4-2.8h-2.8V9.2c0-.8.3-1.4 1.4-1.4h1.5V5.3c-.3 0-1.2-.1-2.2-.1-2.2 0-3.7 1.3-3.7 3.8V11H8.8v2.8h2.4V21h3Z" />,
    heart: <><path d="M20.8 8.6c0 5.2-8.8 10.4-8.8 10.4S3.2 13.8 3.2 8.6A4.6 4.6 0 0 1 12 6.3a4.6 4.6 0 0 1 8.8 2.3Z" /><path d="M8 11h2l1.2-2.2 2.1 4.4 1.2-2.2H17" /></>,
    home: <><path d="m3 10 9-7 9 7" /><path d="M5 9v11h14V9M9 20v-6h6v6" /></>,
    linkedin: <><rect x="4" y="4" width="16" height="16" rx="2" /><path d="M8 10v6m0-9v.01M12 16v-6m0 2.5a2.5 2.5 0 0 1 5 0V16" /></>,
    lock: <><rect x="4" y="10" width="16" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" /></>,
    mail: <><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3 7 9 6 9-6" /></>,
    menu: <><path d="M4 7h16M4 12h16M4 17h16" /></>,
    moon: <path d="M20.5 15.5A8.5 8.5 0 0 1 8.5 3.5 8.5 8.5 0 1 0 20.5 15.5Z" />,
    phone: <><path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.4 19.4 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7l.5 3.1a2 2 0 0 1-.6 1.7L7.7 9.8a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 1.7-.6l3.1.5a2 2 0 0 1 2.2 2.5Z" /></>,
    pound: <><path d="M15.5 5.5a3.5 3.5 0 0 0-7 0v7.2c0 2.3-.9 4.2-2 5.3h12" /><path d="M6 12h8m-6-7h8" /></>,
    shield: <><path d="M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11Z" /><path d="m9 12 2 2 4-4" /></>,
    sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4 1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></>,
    therapy: <><path d="M8 3h8v5a4 4 0 0 1-8 0V3Z" /><path d="M6 3h12M12 12v9m-4 0h8" /></>,
    'twitter-x': <path fill="currentColor" stroke="none" d="M18.9 2h3.2l-7 8 8.2 12h-6.4l-5-7.3L5.5 22H2.2l7.5-8.6L1.8 2h6.6l4.5 6.7L18.9 2Zm-1.1 18h1.8L7.4 3.9H5.5L17.8 20Z" />,
    users: <><path d="M16 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2" /><circle cx="10" cy="7" r="4" /><path d="M20 21v-2a4 4 0 0 0-3-3.9m-1-12a4 4 0 0 1 0 7.8" /></>,
    whatsapp: <><path d="M20.2 9.1A8.3 8.3 0 0 0 12 3.8a8.3 8.3 0 0 0-7.1 12.8L3 21l5.1-1.4A8.3 8.3 0 0 0 12 20.2a8.3 8.3 0 0 0 8.2-11.1Z" /><path d="M9 8.2c.2-.4.4-.4.7-.4h.5c.2 0 .4 0 .5.4l.7 1.6c.1.2.1.4-.1.6l-.5.6c-.2.2-.2.4 0 .6.5.9 1.2 1.5 2.1 1.9.2.1.4.1.6-.1l.7-.8c.2-.2.4-.3.6-.2l1.6.8c.2.1.4.2.4.4 0 .3-.2 1.1-.7 1.5-.5.4-1.1.6-1.8.5-.8-.1-1.9-.5-3.1-1.5-1.4-1.2-2.3-2.7-2.5-3.7-.2-.9.1-1.7.5-2.2Z" /></>,
    x: <><path d="m18 6-12 12M6 6l12 12" /></>,
  }
  return <svg {...shared}>{paths[name]}</svg>
}
