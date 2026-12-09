// Design tokens mirroring the Officetracker web design system so the two
// clients feel like one product. Values are copied from the :root tokens in
// internal/embed/static/app.css (the matching --token is noted beside each);
// change them there first, then here.
export const colors = {
  // Page + surfaces
  bg: '#f3f6f6', // --color-bg
  surface: '#ffffff', // --color-surface
  navBg: '#ddeeee', // --color-brand-tint
  border: '#dbe3e3', // --color-border
  borderStrong: '#b9c6c6', // --color-border-strong (also dashed "planned" outlines)
  cellBg: '#f5f8f8', // --color-surface-sunken
  fieldBg: '#f5f8f8', // --color-surface-sunken
  tableHeaderBg: '#f5f8f8', // --color-surface-sunken

  // Text
  text: '#1d2528', // --color-text
  textMuted: '#5a686c', // --color-text-muted
  textFaint: '#6c757d', // mobile only: faint labels, hints, footer

  // Brand + status
  accent: '#24292e', // --color-accent (buttons / wordmark)
  brandTint: '#eef7f6', // --color-brand-tint-soft (login background)
  danger: '#c9362c', // --color-danger (errors, destructive actions)
  todayRing: '#f5b301', // --color-today
};

// "Officetracker" wordmark font (Google Calistoga), loaded at runtime in App.tsx.
export const fonts = {
  wordmark: 'Calistoga_400Regular',
};

export const spacing = {
  xs: 4,
  sm: 8,
  md: 12,
  lg: 16,
  xl: 24,
};

// --radius-sm / --radius-md / --radius-lg
export const radius = {
  sm: 6,
  md: 10,
  lg: 14,
};
