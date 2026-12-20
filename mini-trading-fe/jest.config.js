const { transform } = require('jest-expo/jest-preset');

const SOURCE_FILES = '\\.[jt]sx?$';
const [babelJest, babelOptions] = transform[SOURCE_FILES];

/** @type {import('jest').Config} */
module.exports = {
  preset: 'jest-expo',
  transform: {
    // The app is built with React Compiler (app.json), which changes how hooks behave. Expo doesn't
    // turn it on for tests, so without this they could pass on code that fails in the app.
    [SOURCE_FILES]: [
      babelJest,
      { ...babelOptions, caller: { ...babelOptions.caller, supportsReactCompiler: true } },
    ],
  },
  setupFiles: ['<rootDir>/test/setup/block-network.ts'],
  passWithNoTests: false,
  testPathIgnorePatterns: ['/node_modules/', '<rootDir>/example/'],
  modulePathIgnorePatterns: ['<rootDir>/example/'],
};
