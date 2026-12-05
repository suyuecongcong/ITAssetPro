import assert from 'node:assert/strict';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const checkerPath = fileURLToPath(new URL('./check-js-syntax.mjs', import.meta.url));

test('checks JavaScript paths in locale-independent order', async (t) => {
  const directory = await mkdtemp(join(tmpdir(), 'itassetpro-js-sort-'));
  t.after(() => rm(directory, { recursive: true, force: true }));

  const webRoot = join(directory, 'web');
  await mkdir(webRoot);
  await Promise.all([
    writeFile(join(webRoot, 'Z.js'), '@', 'utf8'),
    writeFile(join(webRoot, 'a.js'), '@', 'utf8'),
  ]);

  const result = spawnSync(process.execPath, [checkerPath], {
    cwd: directory,
    encoding: 'utf8',
  });

  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /web[/\\]Z\.js/);
});
