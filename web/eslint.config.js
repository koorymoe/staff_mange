import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import tseslint from 'typescript-eslint'
import { defineConfig, globalIgnores } from 'eslint/config'

export default defineConfig([
  globalIgnores(['dist', 'dist-power']),
  {
    files: ['**/*.{ts,tsx}'],
    extends: [js.configs.recommended, tseslint.configs.recommended, reactHooks.configs.flat.recommended],
    languageOptions: { globals: globals.browser },
    rules: {
      // قاعدة دازاي: نوافذ المتصفح ممنوعة (محجوبة على بعض الأجهزة) — ui/dialogs
      'no-restricted-globals': ['error',
        { name: 'confirm', message: 'ممنوع confirm() — استعمل askConfirm من ui/dialogs' },
        { name: 'prompt', message: 'ممنوع prompt() — استعمل askInput من ui/dialogs' },
        { name: 'alert', message: 'ممنوع alert() — استعمل toast من ui/toast' }],
      'no-restricted-properties': ['error',
        { object: 'window', property: 'confirm', message: 'ممنوع window.confirm' },
        { object: 'window', property: 'prompt', message: 'ممنوع window.prompt' },
        { object: 'window', property: 'alert', message: 'ممنوع window.alert' }],
      // الطلبات من lib/api بس — حتى ما تنادي صفحة شي بلا ترويسات الحماية
      'no-restricted-syntax': ['error',
        { selector: "CallExpression[callee.name='fetch']", message: 'استعمل api() من lib/api' }],
    },
  },
  { files: ['src/lib/api.ts'], rules: { 'no-restricted-syntax': 'off' } },
])
