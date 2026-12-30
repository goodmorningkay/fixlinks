// Build the original app only for the installed migration test.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { cp, mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { createInstaller } from './build.mjs';

const require = createRequire(import.meta.url);
const installerRequire = createRequire(require.resolve('electron-winstaller'));
const { createPackage, extractAll, uncache } =
  installerRequire('@electron/asar');

async function verifyLinks(source) {
  const {
    rewriteSocialLink,
    validateTargetHostname,
    DEFAULT_LINK_REWRITE_OPTIONS: defaults
  } = await import(
    pathToFileURL(join(source, 'dist', 'link-transformer.js')).href
  );
  const { cases, hosts } = JSON.parse(
    await readFile('test/fixtures/links.json', 'utf8')
  );
  for (const { input, options = {}, expected } of cases) {
    const { targetHosts, removeMetadata = false, ...services } = options;
    const actual = rewriteSocialLink(input, {
      removeMetadata,
      services: { ...defaults.services, ...services },
      targetHosts: { ...defaults.targetHosts, ...targetHosts }
    });
    assert.equal(actual, expected, input);
  }
  for (const { input, expected } of hosts) {
    assert.equal(validateTargetHostname(input), expected, input);
  }
}

export async function legacyRelease({
  root,
  config,
  exe,
  product,
  output,
  run,
  winPath
}) {
  const source = join(root, 'legacy');
  await mkdir(source);
  const archive = join(root, 'legacy.tar');
  execFileSync('git', [
    'archive',
    '--format=tar',
    '--output',
    archive,
    'v1.4.0'
  ]);
  execFileSync('tar', ['-xf', archive, '-C', source]);
  for (const args of [
    ['ci', '--no-fund', '--no-audit'],
    ['run', 'package', '--', '--platform=win32', '--arch=x64']
  ]) {
    execFileSync(process.execPath, [process.env.npm_execpath, ...args], {
      cwd: source,
      stdio: 'inherit'
    });
  }
  await verifyLinks(source);
  const appDirectory = join(source, 'out', 'FixLinks-win32-x64');
  const appSource = join(root, 'reference');
  const asar = join(appDirectory, 'resources', 'app.asar');
  extractAll(asar, appSource);
  // The installer will read package.json from the rebuilt archive.
  uncache(asar);
  const metadata = JSON.parse(
    await readFile(join(appSource, 'package.json'), 'utf8')
  );
  assert.equal(metadata.version, '1.4.0');
  Object.assign(metadata, {
    name: config.id,
    productName: product,
    main: 'installed-app.cjs'
  });
  await writeFile(join(appSource, 'package.json'), JSON.stringify(metadata));
  await cp(
    'test/fixtures/installed-app.cjs',
    join(appSource, 'installed-app.cjs')
  );
  await writeFile(
    join(appSource, 'installed-test.json'),
    JSON.stringify(config)
  );
  await createPackage(appSource, asar);
  await rename(join(appDirectory, 'FixLinks.exe'), join(appDirectory, exe));
  await run(require.resolve('electron-winstaller/vendor/rcedit.exe'), [
    winPath(join(appDirectory, exe)),
    '--set-version-string',
    'ProductName',
    product,
    '--set-version-string',
    'CompanyName',
    metadata.author,
    '--set-file-version',
    metadata.version,
    '--set-product-version',
    metadata.version
  ]);
  await createInstaller({
    appDirectory,
    outputDirectory: output,
    name: config.id,
    exe,
    version: metadata.version,
    setupExe: 'FixLinksUpdateTestSetup.exe',
    noMsi: true,
    noDelta: true,
    skipUpdateIcon: true
  });
}
