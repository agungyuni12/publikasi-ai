/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        cream: '#fffaf4',
        apricot: '#f3bd93',
        orange: '#d97745',
        ink: '#38291f',
        muted: '#8d7b6c',
      },
      fontFamily: {
        display: ['Georgia', 'Times New Roman', 'serif'],
        sans: ['Inter', 'Avenir Next', 'ui-sans-serif', 'system-ui', 'sans-serif'],
      },
      boxShadow: {
        card: '0 16px 42px rgba(89, 57, 34, 0.07)',
      },
    },
  },
  plugins: [],
}
