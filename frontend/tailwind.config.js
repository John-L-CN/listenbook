/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{vue,js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        // 语义色：由 CSS 变量驱动，支持深色/浅色两套主题
        base: 'rgb(var(--c-base) / <alpha-value>)',
        base2: 'rgb(var(--c-base2) / <alpha-value>)',
        header: 'rgb(var(--c-header) / <alpha-value>)',
        surface: 'rgb(var(--c-surface) / <alpha-value>)',
        surface2: 'rgb(var(--c-surface2) / <alpha-value>)',
        edge: 'rgb(var(--c-edge) / <alpha-value>)',
        strong: 'rgb(var(--c-strong) / <alpha-value>)',
        strong2: 'rgb(var(--c-strong2) / <alpha-value>)',
        muted: 'rgb(var(--c-muted) / <alpha-value>)',
        'nav-active': 'rgb(var(--c-nav-active))',
        'nav-hover': 'rgb(var(--c-nav-hover))',
      },
    },
  },
  plugins: [],
}
