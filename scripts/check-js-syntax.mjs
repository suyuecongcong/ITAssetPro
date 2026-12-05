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

        if (entry.isDirectory()) return findJavaScriptFiles(path);
        return entry.isFile() && entry.name.endsWith('.js') ? [path] : [];
      }),
  );

  return files.flat();
}

const files = await findJavaScriptFiles(webRoot);

for (const file of files) {
  const filename = relative(process.cwd(), file);
  const source = await readFile(file, 'utf8');
  new vm.Script(source, { filename });
}

console.log(`Checked ${files.length} JavaScript files`);
