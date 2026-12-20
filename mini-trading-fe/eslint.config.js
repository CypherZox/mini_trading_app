const { defineConfig, globalIgnores } = require('eslint/config');
const expoConfig = require('eslint-config-expo/flat');

const TEST_FILES = ['**/*.test.ts', '**/*.test.tsx'];

const testCode = {
  regex: '^@test/',
  message: 'Production code must not import test infrastructure.',
};
const generatedTypes = {
  regex: 'api/generated/',
  message: 'Generated API types are only for src/api. Use a domain entity.',
};
const outsideDomain = {
  regex: '^(?!\\./|@/domain/)',
  message: 'Domain code may only import other domain code (constitution II).',
};
const impureGlobals = [
  'Date',
  'fetch',
  'performance',
  'requestAnimationFrame',
  'setInterval',
  'setTimeout',
  'WebSocket',
];

// For one file, a later no-restricted-imports replaces an earlier one, so each lists all it needs.
module.exports = defineConfig([
  globalIgnores([
    'dist/**',
    'example/**',
    '.expo/**',
    'android/**',
    'ios/**',
    'src/api/generated/**',
  ]),
  expoConfig,
  {
    files: ['**/*.ts', '**/*.tsx'],
    rules: {
      '@typescript-eslint/no-explicit-any': 'error',
    },
  },
  {
    files: ['src/**/*.ts', 'src/**/*.tsx'],
    ignores: TEST_FILES,
    rules: {
      'no-restricted-imports': ['error', { patterns: [testCode, generatedTypes] }],
    },
  },
  {
    files: ['src/api/**/*.ts'],
    ignores: TEST_FILES,
    rules: {
      'no-restricted-imports': ['error', { patterns: [testCode] }],
    },
  },
  {
    files: ['src/domain/**/*.ts'],
    ignores: TEST_FILES,
    rules: {
      'no-restricted-imports': ['error', { patterns: [outsideDomain] }],
      'no-restricted-globals': [
        'error',
        ...impureGlobals.map((name) => ({
          name,
          message: 'Domain code must be deterministic (constitution II).',
        })),
      ],
      'no-restricted-properties': [
        'error',
        {
          object: 'Math',
          property: 'random',
          message: 'Domain code must be deterministic (constitution II).',
        },
      ],
    },
  },
]);
