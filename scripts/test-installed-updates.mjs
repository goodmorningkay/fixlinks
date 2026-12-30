import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { existsSync } from 'node:fs';
import {
  cp,
  mkdir,
  mkdtemp,
  readFile,
  rename,
  rm,
  writeFile
} from 'node:fs/promises';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join, resolve, sep } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

import { UpdateFeed } from '../test/fixtures/update-feed.mjs';
import { build, make } from './build.mjs';
import { legacyRelease } from './legacy-test.mjs';

const ELECTRON = '1.4.0';
const FIRST_GO = '2.0.0';
const NEXT_GO = '2.0.1';

const require = createRequire(import.meta.url);
const project = dirname(dirname(fileURLToPath(import.meta.url)));
const wine = process.argv.includes('--wine');
if (wine) {
  assert.ok(
    process.platform === 'linux' && process.env.WINEPREFIX,
    'Use an isolated Wine prefix.'
  );
} else {
  assert.equal(process.platform, 'win32', 'This test needs Windows.');
}
const winPath = (path) => (wine ? `Z:${path.replaceAll('/', '\\')}` : path);
const goOnly = process.argv.includes('--go-only');
const exe = 'FixLinksUpdateTest.exe';
const id = `fixlinks-update-test-${Date.now()}`;
const root = join(project, 'out', id);
const install = join(root, 'installed', id);
const profile = join(root, 'profile');
const configPath = join(profile, 'config.json');
const betaPath = join(profile, 'config-go.json');
const versions = goOnly ? [FIRST_GO, NEXT_GO] : [ELECTRON, FIRST_GO, NEXT_GO];
const feed = new UpdateFeed(id, versions[0]);
const report = {
  id,
  root,
  versions,
  environment: wine ? 'Wine' : 'Windows',
  checks: [],
  requests: feed.requests,
  result: 'running'
};
await mkdir(root, { recursive: true });
const controlProbe = createServer();
await new Promise((resolve) => controlProbe.listen(0, '127.0.0.1', resolve));
const controlPort = controlProbe.address().port;
await new Promise((resolve) => controlProbe.close(resolve));
const token = randomUUID();
await feed.start();
const config = {
  id,
  feed: feed.url,
  controlPort,
  token,
  profile: winPath(profile),
  log: winPath(join(root, 'events.jsonl'))
};

function run(executable, args, timeout = 120_000) {
  return new Promise((resolve, reject) => {
    const child = spawn(
      wine ? 'wine' : executable,
      wine ? [executable, ...args] : args,
      { windowsHide: true, cwd: root }
    );
    let output = '';
    child.stdout?.on('data', (chunk) => {
      output += chunk;
    });
    child.stderr?.on('data', (chunk) => {
      output += chunk;
    });
    const timer = setTimeout(() => {
      child.kill();
      reject(new Error(`Timed out: ${executable}\n${output}`));
    }, timeout);
    child.on('error', (error) => {
      clearTimeout(timer);
      reject(error);
    });
    child.on('exit', (code) => {
      clearTimeout(timer);
      if (code === 0) {
        resolve(output);
      } else {
        reject(new Error(`${executable} exited ${code}\n${output}`));
      }
    });
  });
}

async function request(path = '/status', input) {
  const response = await fetch(`http://127.0.0.1:${controlPort}${path}`, {
    method: input ? 'POST' : 'GET',
    headers: { 'x-test-token': token },
    body: input ? JSON.stringify(input) : undefined,
    signal: AbortSignal.timeout(3000)
  });
  const result = await response.json();
  assert.ok(response.ok, JSON.stringify(result));
  return result;
}

async function until(label, predicate, timeout = 60_000) {
  const end = Date.now() + timeout;
  let last;
  while (Date.now() < end) {
    try {
      last = await request();
    } catch {
      // The control connection closes while an update restarts the app.
      await delay(250);
      continue;
    }
    // A broken assertion in a predicate must fail the test immediately.
    if (await predicate(last)) {
      return last;
    }
    await delay(250);
  }
  throw new Error(`Timed out: ${label}. Last state: ${JSON.stringify(last)}`);
}

async function click(label) {
  return request('/click', { label });
}

function passed(check, detail) {
  console.log(`PASS: ${check}`);
  report.checks.push({ check, detail, time: new Date().toISOString() });
}

const has = (state, label) =>
  state.menu?.some((item) => item.label === label && item.enabled);

async function release(version, staging) {
  console.log(`Build isolated release ${version}`);
  const directory = join(staging, `build-${version}`);
  const output = join(staging, `release-${version}`);
  const product = `FixLinks Test ${id.split('-').at(-1)}`;
  if (version === ELECTRON) {
    await legacyRelease({
      root: staging,
      config,
      exe,
      product,
      output,
      run,
      winPath
    });
    passed('Electron 1.4.0 matches the shared link and hostname cases');
  } else {
    const options = {
      directory,
      output,
      id,
      exe,
      version,
      product,
      test: true
    };
    await build(options);
    await writeFile(
      join(directory, 'installed-test.json'),
      JSON.stringify(config)
    );
    await make(options);
  }
  feed.releases.set(version, output);
}

const updateExe = join(install, 'Update.exe');
const installer = join(root, 'installed', 'SquirrelTemp', 'Update.exe');
// Exercise the stable launcher used by the Go app's login entry.
const launch = () => run(join(install, exe), ['--started-at-login']);

async function installRelease(version) {
  await run(installer, [
    `--install=${winPath(feed.releases.get(version))}`,
    '--silent'
  ]);
  if (version === ELECTRON) {
    // The archived Electron test driver requires Squirrel's process launcher.
    // Its updater finishes copying Update.exe after the installer exits.
    await delay(1500);
    await run(updateExe, [`--processStart=${exe}`]);
  } else {
    await launch();
  }
  const state = await until(
    `installed ${version}`,
    (s) => s.version === version && has(s, 'Check for update')
  );
  assert.ok(
    state.isPackaged &&
      state.execPath.toLowerCase().startsWith(winPath(install).toLowerCase())
  );
  passed(`Installed and started ${version}`, state.execPath);
  return state;
}

async function quit() {
  try {
    await click('Exit');
  } catch {
    /* The process can exit before it replies. */
  }
  await delay(1000);
}

async function uninstall() {
  assert.ok(resolve(install).startsWith(resolve(root) + sep));
  await run(updateExe, ['--uninstall', '--silent']);
  for (const v of report.versions) {
    assert.ok(
      !existsSync(join(install, `app-${v}`, exe)),
      'The app was not removed'
    );
  }
}

async function savedConfig() {
  assert.ok(!existsSync(betaPath), 'The beta file is still in use');
  return JSON.parse(await readFile(configPath, 'utf8'));
}

async function checkPublicFeed() {
  const publicFeed = await fetch(
    'https://update.electronjs.org/goodmorningkay/fixlinks/win32-x64/1.3.0/RELEASES',
    { signal: AbortSignal.timeout(20_000) }
  );
  assert.ok(publicFeed.ok);
  const publicManifest = await publicFeed.text();
  assert.match(
    publicManifest,
    /https:\/\/github\.com\/goodmorningkay\/fixlinks\/releases\/download\/v[\d.]+\/fixlinks-[\d.]+-full\.nupkg/
  );
  passed('The public GitHub feed returns a usable Squirrel package URL');
}

async function prepareReleases(staging) {
  for (const version of report.versions) {
    await release(version, staging);
  }
  await mkdir(profile, { recursive: true });
  // Keep the bootstrap outside the installation Squirrel creates.
  await mkdir(dirname(installer), { recursive: true });
  await cp(
    require.resolve('electron-winstaller/vendor/Squirrel.exe'),
    installer
  );
  assert.ok(resolve(install).startsWith(resolve(root) + sep));
}

async function testFreshInstall() {
  const state = await installRelease(FIRST_GO);
  assert.equal(state.login.openAtLogin, true);
  const defaults = {
    automaticUpdates: true,
    runAtLogin: true,
    removeMetadata: false,
    instagram: true,
    twitter: true,
    tiktok: true,
    targetHosts: {
      instagram: 'kkinstagram.com',
      twitter: 'fixupx.com',
      tiktok: 'tnktok.com'
    }
  };
  assert.deepEqual(await savedConfig(), defaults);
  await click('Automatic updates');
  await click('Enabled');
  const post = 'https://x.com/test/status/123?ref=keep';
  await request('/clipboard', { text: post });
  await delay(150);
  assert.equal((await request()).clipboardText, post);
  await click('Enabled');
  await until(
    'resume',
    (s) => s.clipboardText === 'https://fixupx.com/test/status/123?ref=keep'
  );
  await click('Run at login');
  assert.equal((await request()).login.openAtLogin, false);
  passed('A fresh Go install uses the defaults, pauses and resumes');
  await quit();

  // The beta used the same format under a different name.
  await rename(configPath, betaPath);
  await launch();
  await until('beta settings', (s) => s.version === FIRST_GO);
  assert.deepEqual(await savedConfig(), {
    ...defaults,
    automaticUpdates: false,
    runAtLogin: false
  });
  passed('The first stable launch moves beta preferences to config.json');
  await quit();
  await uninstall();
  await rename(configPath, join(root, 'fresh-settings.json'));
}

async function testMigration() {
  const saved = {
    automaticUpdates: false,
    runAtLogin: false,
    removeMetadata: true,
    instagram: true,
    twitter: false,
    tiktok: true,
    targetHosts: {
      instagram: 'test.example.com',
      twitter: 'x.example.com',
      tiktok: 'tiktok.example.com'
    }
  };
  await writeFile(configPath, JSON.stringify(saved));
  await installRelease(feed.latest);
  if (!goOnly) {
    await click('Run at login');
    saved.runAtLogin = true;
    feed.latest = FIRST_GO;
    await click('Check for update');
    await until(
      'Electron download',
      (s) => has(s, 'Restart to update'),
      120_000
    );
    await click('Restart to update');
    const state = await until(
      'Electron to Go',
      (s) => s.version === FIRST_GO && has(s, 'Check for update'),
      120_000
    );
    assert.deepEqual(await savedConfig(), saved);
    assert.equal(state.login.openAtLogin, true);
    await click('Run at login');
    saved.runAtLogin = false;
    passed(
      'Electron updated to Go and retained the settings and startup entry'
    );
  }
  return saved;
}

async function testManualChecks(saved) {
  await click('Check for update');
  const state = await until('no update result', (state) =>
    state.messages.some(
      (message) => message.message === 'FixLinks is up to date.'
    )
  );
  passed('Manual check works with automatic updates disabled');
  await click('Run at login');
  saved.runAtLogin = true;
  assert.equal((await request()).login.openAtLogin, true);
  passed('Run at login uses the stable installed executable');
  const messages = state.messages.length;
  feed.mode = 'offline';
  await click('Check for update');
  await until(
    'connection failure',
    (state) => state.messages.length > messages
  );
  await request('/clipboard', {
    text: 'https://www.instagram.com/p/TEST?remove=1'
  });
  await until(
    'clipboard monitor after network failure',
    (state) => state.clipboardText === 'https://test.example.com/p/TEST'
  );
  passed('Failed update checks preserve clipboard processing');
}

async function testInterruptedDownload() {
  feed.mode = 'interrupt';
  feed.latest = NEXT_GO;
  const errorCount = (await request()).messages.length;
  await click('Check for update');
  await until(
    'interrupted download failure',
    (state) => state.messages.length > errorCount,
    120_000
  );
  assert.ok(feed.interrupted > 0);
  passed('An interrupted native download fails and permits retry');
  feed.mode = 'normal';
  await click('Check for update');
  await assert.rejects(() => click('Check for update'), /unavailable/);
  await until(
    'native download completes',
    (state) => has(state, 'Restart to update'),
    120_000
  );
  const state = await request();
  assert.ok(
    state.history.some((items) =>
      items.some(
        (item) => item.label === 'Downloading update…' && !item.enabled
      )
    )
  );
  passed('The real updater downloads and stages the newer full package');
}

async function testRestartWithSettingsOpen(saved) {
  await click('Fix services...');
  await until('settings window', (state) => state.windows.length === 1);
  await request('/dialog', { response: 0 });
  await click('Restart to update');
  await until('return to settings', (state) =>
    state.messages.some(
      (message) => message.buttons?.[0] === 'Return to settings'
    )
  );
  assert.equal((await request()).windows.length, 1);
  passed('Restart returns to open settings when requested');
  await assert.rejects(
    () =>
      request('/save-settings', {
        hosts: { ...saved.targetHosts, instagram: 'https://invalid.example' }
      }),
    /save failed/
  );
  assert.equal((await request()).windows.length, 1);
  assert.deepEqual(await savedConfig(), saved);
  passed('An invalid hostname keeps the dialog open and the file unchanged');
  saved.targetHosts.instagram = 'saved.example.com';
  await request('/save-settings', { hosts: saved.targetHosts });
  assert.deepEqual(await savedConfig(), saved);
  passed('Settings can be saved before restarting');
  await click('Fix services...');
  await until('settings reopened', (state) => state.windows.length === 1);
  await request('/dialog', { response: 1 });
  await click('Restart to update');
  const state = await until(
    'restarted newer release',
    (state) => state.version === NEXT_GO && has(state, 'Check for update'),
    120_000
  );
  assert.ok(state.execPath.includes(`app-${NEXT_GO}`));
  assert.deepEqual(await savedConfig(), saved);
  assert.equal(state.login.openAtLogin, true);
  await request('/clipboard', {
    text: 'https://www.instagram.com/p/AFTER?remove=1'
  });
  await until(
    'clipboard after update',
    (state) => state.clipboardText === 'https://saved.example.com/p/AFTER'
  );
  passed(
    'Restart starts the newer installed version and preserves settings and clipboard processing',
    { version: state.version, execPath: state.execPath }
  );
  const pid = state.pid;
  await run(join(install, `app-${NEXT_GO}`, exe), []);
  assert.equal((await request()).pid, pid);
  passed('The single-instance lock survives the update');
}

async function testAutomaticUpdates(saved) {
  await click('Automatic updates');
  const requestCount = report.requests.length;
  await until(
    'automatic startup check',
    (state) =>
      report.requests.length > requestCount && has(state, 'Check for update'),
    45_000
  );
  assert.equal((await request()).messages.length, 0);
  passed('Automatic checks run after 30 seconds and stay quiet when current');
  await click('Automatic updates');
  await click('Run at login');
  await quit();
  await uninstall();
  await installRelease(FIRST_GO);
  await click('Automatic updates');
  await until(
    'background update ready',
    (state) => has(state, 'Restart to update'),
    120_000
  );
  passed('An automatic check downloads and stages the newer release');
  await quit();
  await launch();
  const state = await until(
    'normal launch uses the staged update',
    (state) => state.version === NEXT_GO && has(state, 'Check for update')
  );
  assert.equal(state.login.openAtLogin, false);
  saved.automaticUpdates = true;
  saved.runAtLogin = false;
  assert.deepEqual(await savedConfig(), saved);
  passed('Normal exit and launch start the staged version and retain settings');
}

async function testRollback(saved) {
  await quit();
  await uninstall();
  const state = await installRelease(ELECTRON);
  assert.deepEqual(await savedConfig(), saved);
  assert.equal(state.login.openAtLogin, saved.runAtLogin);
  passed('Reinstalling Electron keeps the settings saved in Go');
}

// Keep the report, events and profiles. The Electron tree and all three
// installer builds take close to 1 GiB and are only needed by this test.
const staging = await mkdtemp(join(tmpdir(), 'fixlinks-fixtures-'));
try {
  await checkPublicFeed();
  await prepareReleases(staging);
  await testFreshInstall();

  // Each step continues from the installed state left by the preceding step.
  // Keep the expected preferences separate from the files the app writes.
  const expected = await testMigration();
  await testManualChecks(expected);
  await testInterruptedDownload();
  await testRestartWithSettingsOpen(expected);
  await testAutomaticUpdates(expected);
  if (!goOnly) {
    await testRollback(expected);
  }
  report.result = 'passed';
} catch (error) {
  report.result = 'failed';
  report.error = error.stack;
  console.error(error);
  process.exitCode = 1;
} finally {
  try {
    const state = await request();
    if (
      state.menu?.some((item) => item.label === 'Run at login' && item.checked)
    ) {
      await click('Run at login');
    }
    await click('Exit');
  } catch {
    /* App shutdown can close the response. */
  }
  await delay(1000);
  try {
    if (existsSync(updateExe)) {
      await uninstall();
      report.cleanup = 'uninstalled';
    }
  } catch (error) {
    report.cleanup = String(error);
    report.result = 'failed';
    process.exitCode = 1;
  }
  await feed.close();
  try {
    await rm(staging, { recursive: true, force: true, maxRetries: 5 });
  } catch (error) {
    report.stagingError = String(error);
    report.result = 'failed';
    process.exitCode = 1;
  }
  await writeFile(
    join(root, 'report.json'),
    `${JSON.stringify(report, null, 2)}\n`
  );
  console.log(
    `Installed update test: ${report.result}. Report: ${join(root, 'report.json')}`
  );
}
