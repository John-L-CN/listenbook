/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{vue,js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        // Apple HIG 语义色：由 CSS 变量驱动，支持浅色（默认）与黑曜石深色双主题
        base: 'rgb(var(--c-base) / <alpha-value>)',
        base2: 'rgb(var(--c-base2) / <alpha-value>)',
        header: 'rgb(var(--c-header) / <alpha-value>)',
        surface: 'rgb(var(--c-surface) / <alpha-value>)',
        surface2: 'rgb(var(--c-surface2) / <alpha-value>)',
        surface3: 'rgb(var(--c-surface3) / <alpha-value>)',
        edge: 'rgb(var(--c-edge) / <alpha-value>)',
        strong: 'rgb(var(--c-strong) / <alpha-value>)',
        strong2: 'rgb(var(--c-strong2) / <alpha-value>)',
        muted: 'rgb(var(--c-muted) / <alpha-value>)',
        accent: 'rgb(var(--c-accent) / <alpha-value>)',
        'accent-hover': 'rgb(var(--c-accent-hover) / <alpha-value>)',
        ink: 'rgb(var(--c-ink) / <alpha-value>)',
        'ink-fg': 'rgb(var(--c-ink-fg) / <alpha-value>)',
        success: 'rgb(var(--c-success) / <alpha-value>)',
        warning: 'rgb(var(--c-warning) / <alpha-value>)',
        danger: 'rgb(var(--c-danger) / <alpha-value>)',
        'nav-active': 'var(--c-nav-active)',
        'nav-hover': 'var(--c-nav-hover)',
      },
    },
  },
  plugins: [],
}
