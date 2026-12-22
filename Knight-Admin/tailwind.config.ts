import type { Config } from 'tailwindcss'

export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        obsidian: '#0D1117',
        panel: '#161B22',
        'panel-elevated': '#1C222B',
        border: '#2A313C',
        hp: '#E5534B',
        shield: '#58A6FF',
        gems: '#8B5CF6',
        gold: '#F2B84B',
        healthy: '#3FB950',
        energy: '#39C5CF',
      },
      fontFamily: {
        mono: [
          'ui-monospace',
          'SFMono-Regular',
          'Menlo',
          'Monaco',
          'Consolas',
          'Liberation Mono',
          'monospace',
        ],
      },
      boxShadow: {
        tactical: '0 8px 28px rgba(0, 0, 0, 0.45)',
      },
    },
  },
  plugins: [],
} satisfies Config
