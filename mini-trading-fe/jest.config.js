const SOURCE_FILES = '\\.[jt]sx?$';
/** The chart runs inside a web page on every platform, so these need a DOM instead of native views. */
const DOM_TESTS = [
  '<rootDir>/src/components/chart/chart-renderer.test.ts',
  '<rootDir>/src/components/chart/stock-chart-dom.test.tsx',
];

function createProject(preset, options) {
  const [babelJest, babelOptions] = require(`${preset}/jest-preset`).transform[SOURCE_FILES];
  return {
    preset,
    transform: {
      // The app is built with React Compiler (app.json), which changes how hooks behave. Expo
      // doesn't turn it on for tests, so without this they could pass on code that fails in the app.
      [SOURCE_FILES]: [
        babelJest,
        { ...babelOptions, caller: { ...babelOptions.caller, supportsReactCompiler: true } },
      ],
    },
    setupFiles: ['<rootDir>/test/setup/block-network.ts'],
    modulePathIgnorePatterns: ['<rootDir>/example/'],
    ...options,
  };
}

/** @type {import('jest').Config} */
module.exports = {
  passWithNoTests: false,
  projects: [
    createProject('jest-expo', {
      displayName: 'app',
      testPathIgnorePatterns: ['/node_modules/', '<rootDir>/example/', ...DOM_TESTS],
    }),
    createProject('jest-expo/web', { displayName: 'dom', testMatch: DOM_TESTS }),
  ],
};
