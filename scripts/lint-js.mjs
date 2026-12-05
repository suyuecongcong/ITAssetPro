#!/usr/bin/env node
// Simple lint script for the JS code base. Wraps the existing
// check-js-syntax.mjs parser so `npm run lint` exists without requiring an
// external eslint dependency. Skips vendored libraries under web/static/js/vendor.
import { readFile, readdir } from 'node:fs/promises';
import { join, relative } from 'node:path';
import vm from 'node:vm';

const webRoot = join(process.cwd(), 'web');

async function findJavaScriptFiles(directory) {
  const entries = await readdir(directory, { withFileTypes: true });
  const files = await Promise.all(
    entries
      .sort((left, right) => (left.name < right.name ? -1 : left.name > right.name ? 1 : 0))
      .map(async (entry) => {
        const path = join(directory, entry.name);
        if (entry.isDirectory()) {
          if (entry.name === 'vendor' || entry.name === 'node_modules') return [];
          return findJavaScriptFiles(path);
        }
        return entry.isFile() && entry.name.endsWith('.js') ? [path] : [];
      }),
  );
  return files.flat();
}

const files = await findJavaScriptFiles(webRoot);
if (files.length === 0) {
  console.error('No JavaScript files found under web/');
  process.exit(1);
}

let problems = 0;
for (const file of files) {
  const filename = relative(process.cwd(), file);
  const source = await readFile(file, 'utf8');
  try {
    new vm.Script(source, { filename });
  } catch (err) {
    console.error(`${filename}: parse error: ${err.message}`);
    problems++;
  }
}

if (problems > 0) {
  console.error(`Lint failed with ${problems} problem(s)`);
  process.exit(1);
}
console.log(`Lint passed for ${files.length} JavaScript files`);