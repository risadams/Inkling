import js from '@eslint/js'
import svelte from 'eslint-plugin-svelte'
import globals from 'globals'
import ts from 'typescript-eslint'
import svelteConfig from './svelte.config.js'

export default ts.config(
  // bindings/ is written by `wails3 generate bindings`, and the last two by Playwright.
  { ignores: ['dist/', 'bindings/', 'test-results/', 'playwright-report/'] },
  js.configs.recommended,
  ...ts.configs.recommended,
  ...svelte.configs.recommended,
  { languageOptions: { globals: globals.browser } },
  {
    files: ['*.config.js', '*.config.ts'],
    languageOptions: { globals: globals.node },
  },
  {
    files: ['**/*.svelte', '**/*.svelte.ts'],
    languageOptions: {
      parserOptions: {
        projectService: true,
        extraFileExtensions: ['.svelte'],
        parser: ts.parser,
        svelteConfig,
      },
    },
  },
  {
    // Nearly everything the page does is a call to the backend, which is a promise. One that's
    // dropped loses its failure, and one handed to something that expects a plain function
    // (an event handler, a callback) isn't waited for. These rules need types, so they run
    // where a tsconfig reaches. A promise left to itself on purpose says `void`. The browser
    // tests are nearly all promises too: one that isn't awaited is a step the test skips.
    files: ['src/**/*.ts', 'src/**/*.svelte', 'e2e/**/*.ts'],
    languageOptions: { parserOptions: { projectService: true, extraFileExtensions: ['.svelte'] } },
    rules: {
      '@typescript-eslint/no-floating-promises': 'error',
      '@typescript-eslint/no-misused-promises': 'error',
    },
  },
)
