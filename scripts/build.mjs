import { execFileSync, spawn } from 'node:child_process';
import {
  cp,
  mkdir,
  mkdtemp,
  readdir,
  readFile,
  rename,
  rm,
  writeFile
} from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createWindowsInstaller } from 'electron-winstaller';

const metadata = JSON.parse(
  await readFile(new URL('../package.json', import.meta.url), 'utf8')
);
export const appDirectory = resolve('out/FixLinks-win32-x64');
export const outputDirectory = resolve('out/make/squirrel.windows/x64');

export function goWindows(args, stdio = 'inherit') {
  return execFileSync('go', args, {
    stdio,
    encoding: 'utf8',
    env: { ...process.env, GOOS: 'windows', GOARCH: 'amd64', CGO_ENABLED: '0' }
  });
}

// Include the notices for the packages that are linked into the Windows app.
async function writeLicenses(directory) {
  const modules = goWindows(
    [
      'list',
      '-deps',
      '-f',
      '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}\t{{.Module.Dir}}{{end}}{{end}}',
      './cmd/fixlinks'
    ],
    'pipe'
  );
  const goRoot = execFileSync('go', ['env', 'GOROOT'], {
    encoding: 'utf8'
  }).trim();
  const licenses = [await readFile('LICENSE', 'utf8')];
  for (const entry of new Set([
    `Go\t${goRoot}`,
    ...modules.split(/\r?\n/).filter(Boolean)
  ])) {
    const [name, path] = entry.split('\t');
    licenses.push(name, await readFile(join(path, 'LICENSE'), 'utf8'));
  }
  await writeFile(join(directory, 'LICENSE'), licenses.join('\n'));
}

export async function build({
  directory = appDirectory,
  version = metadata.version,
  exe = 'FixLinks.exe',
  product = metadata.productName,
  test = false
} = {}) {
  const temp = await mkdtemp(join(tmpdir(), 'fixlinks-build-'));
  const dest = join(directory, exe);
  try {
    await mkdir(directory, { recursive: true });
    const raw = join(temp, 'app.exe');
    goWindows([
      'build',
      '-trimpath',
      '-buildvcs=false',
      '-ldflags',
      `-H=windowsgui -s -w -X main.version=${version}`,
      ...(test ? ['-tags', 'installedtest'] : []),
      '-o',
      raw,
      './cmd/fixlinks'
    ]);
    execFileSync(
      'go',
      ['run', './scripts/resources', raw, dest, version, product],
      { stdio: 'inherit' }
    );
    await writeLicenses(directory);
  } finally {
    await rm(temp, { recursive: true, force: true });
  }
  return dest;
}

// Squirrel-Mono passes its 7-Zip path to Wine without quotes. Mono resolves
// symlinks, so a checkout with spaces needs a temporary copy of the tools.
export async function createInstaller(options) {
  const tools = fileURLToPath(
    import.meta.resolve('electron-winstaller/vendor/')
  );
  if (process.platform === 'win32' || !/\s/u.test(tools)) {
    return createWindowsInstaller(options);
  }
  const vendorDirectory = await mkdtemp(join(tmpdir(), 'fixlinks-tools-'));
  try {
    await cp(tools, vendorDirectory, { recursive: true });
    await createWindowsInstaller({ ...options, vendorDirectory });
  } finally {
    await rm(vendorDirectory, { recursive: true, force: true });
  }
}

export async function make({
  directory = appDirectory,
  output = outputDirectory,
  version = metadata.version,
  exe = 'FixLinks.exe',
  product = metadata.productName,
  id = metadata.name,
  test = false
} = {}) {
  await mkdir(output, { recursive: true });
  // Squirrel adds previous packages to RELEASES when it reuses a directory.
  const stage = await mkdtemp(join(output, '.make-'));
  try {
    await createInstaller({
      appDirectory: directory,
      outputDirectory: stage,
      name: id,
      title: product,
      exe,
      version,
      authors: metadata.author,
      description: metadata.description,
      usePackageJson: false,
      nuspecTemplate: resolve('scripts/fixlinks.nuspectemplate'),
      setupExe: exe.replace(/\.exe$/, 'Setup.exe'),
      setupIcon: resolve('assets/fixlinks.ico'),
      noMsi: true,
      noDelta: true,
      skipUpdateIcon: test,
      additionalFiles: test
        ? [{ src: 'installed-test.json', target: 'lib\\net45' }]
        : []
    });
    const files = await readdir(stage);
    for (const file of files) {
      await rename(join(stage, file), join(output, file));
    }
    for (const file of await readdir(output)) {
      if (
        file.startsWith(`${id}-`) &&
        file.endsWith('.nupkg') &&
        !files.includes(file)
      ) {
        await rm(join(output, file));
      }
    }
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(resolve(process.argv[1])).href
) {
  const command = process.argv[2];
  const dest = await build();
  if (command === 'make') {
    await make();
  } else if (command === 'start') {
    spawn(dest, [], { stdio: 'inherit' });
  }
}
