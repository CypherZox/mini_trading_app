// Jest runs this before every test file. Services receive fakes by injection, so a test that
// reaches one of these globals has forgotten to supply one.
function blockGlobal(name: 'fetch' | 'WebSocket'): void {
  Object.defineProperty(globalThis, name, {
    configurable: true,
    writable: true,
    // A regular function rather than an arrow function, so that `new WebSocket()` reaches the throw.
    value: function blocked(): never {
      throw new Error(`Real network access is blocked in tests. Inject a fake ${name} instead.`);
    },
  });
}

blockGlobal('fetch');
blockGlobal('WebSocket');
