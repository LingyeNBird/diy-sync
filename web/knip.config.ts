import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  // The sticky note windows are a second page (note.html, see vite.config.ts).
  entry: ['src/main.tsx', 'src/note/main.tsx'],
  ignore: [
    'src/components/ui/**',
    'src/components/layout/app-title.tsx',
    'src/tanstack-table.d.ts',
  ],
}

export default config