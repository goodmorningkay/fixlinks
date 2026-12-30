import { execFileSync } from 'node:child_process';
import { goWindows } from './build.mjs';

const folders = ['cmd', 'internal', 'scripts/resources'];
switch (process.argv[2]) {
  case 'format':
    execFileSync('gofmt', ['-w', ...folders], { stdio: 'inherit' });
    break;
  case 'check': {
    const changed = execFileSync('gofmt', ['-l', ...folders], {
      encoding: 'utf8'
    }).trim();
    if (changed) {
      throw new Error(
        `Run npm run format to format these Go files\n${changed}`
      );
    }
    break;
  }
  case 'vet':
    goWindows(['vet', './...']);
    goWindows(['vet', '-tags', 'installedtest', './cmd/fixlinks']);
    break;
  case 'measure':
    goWindows(['build', '-trimpath', '-o', 'out/measure.exe', './cmd/measure']);
    execFileSync('out/measure.exe', process.argv.slice(3), {
      stdio: 'inherit'
    });
    break;
  default:
    throw new Error('Unknown Go command.');
}
