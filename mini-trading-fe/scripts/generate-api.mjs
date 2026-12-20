// Generates REST types from the backend contracts. With --check, compares without writing.
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import openapiTS, { astToString } from 'openapi-typescript';

const CONTRACTS = {
  auth: '003-guest-auth/contracts/auth.openapi.yaml',
  instruments: '002-home-list/contracts/instruments.openapi.yaml',
  watchlist: '004-watchlist/contracts/watchlist.openapi.yaml',
  bars: '005-price-history/contracts/bars.openapi.yaml',
};

const specsRoot = new URL('../../specs/', import.meta.url);
const outputRoot = new URL('../src/api/generated/', import.meta.url);

async function generate(contract) {
  const ast = await openapiTS(new URL(contract, specsRoot));
  return `// Generated from specs/${contract} by \`npm run gen:api\`. Do not edit.\n\n${astToString(ast)}`;
}

async function readIfPresent(file) {
  try {
    return await readFile(file, 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
}

const checkOnly = process.argv.includes('--check');
const outdated = [];

for (const [name, contract] of Object.entries(CONTRACTS)) {
  const file = new URL(`${name}.ts`, outputRoot);
  const expected = await generate(contract);
  if ((await readIfPresent(file)) === expected) continue;
  outdated.push(fileURLToPath(file));
  if (!checkOnly) {
    await mkdir(outputRoot, { recursive: true });
    await writeFile(file, expected);
  }
}

if (checkOnly && outdated.length > 0) {
  console.error(`Generated API types are out of date. Run \`npm run gen:api\`.\n${outdated.join('\n')}`);
  process.exitCode = 1;
} else {
  console.log(outdated.length > 0 ? `Updated:\n${outdated.join('\n')}` : 'API types are up to date.');
}
