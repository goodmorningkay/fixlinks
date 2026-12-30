import { once } from 'node:events';
import { createReadStream } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { join } from 'node:path';

// A loopback Squirrel feed for one installed test. Each release directory
// contains its own RELEASES manifest and one full package.
export class UpdateFeed {
  releases = new Map();
  requests = [];
  mode = 'normal';
  interrupted = 0;

  constructor(id, latest) {
    this.id = id;
    this.latest = latest;
    this.server = createServer((req, res) => this.respond(req, res));
  }

  async start() {
    this.server.listen(0, '127.0.0.1');
    await once(this.server, 'listening');
    this.url = `http://127.0.0.1:${this.server.address().port}`;
  }

  async close() {
    const closed = once(this.server, 'close');
    this.server.close();
    this.server.closeAllConnections();
    await closed;
  }

  async respond(req, res) {
    const { url } = req;
    this.requests.push({
      time: new Date().toISOString(),
      url,
      mode: this.mode
    });
    try {
      if (this.mode === 'offline') {
        res.writeHead(503).end('Test connection failure');
        return;
      }
      const path = url.split('?')[0];
      if (path.endsWith('/RELEASES')) {
        res.end(await this.manifest(this.latest));
        return;
      }

      // Never pass an arbitrary URL path to the filesystem.
      const match = /^\/packages\/([^/]+)\/([^/]+)$/.exec(path);
      if (!match) {
        res.writeHead(404).end();
        return;
      }
      const [, version, name] = match;
      const dir = this.releases.get(version);
      if (!dir || name !== `${this.id}-${version}-full.nupkg`) {
        res.writeHead(404).end();
        return;
      }
      this.sendPackage(join(dir, name), res);
    } catch (error) {
      res.writeHead(500).end(String(error));
    }
  }

  async manifest(version) {
    const dir = this.releases.get(version);
    const manifest = await readFile(join(dir, 'RELEASES'), 'utf8');
    const name = manifest.trim().split(/\s+/)[1];
    return manifest.replace(name, `${this.url}/packages/${version}/${name}`);
  }

  sendPackage(path, res) {
    const stream = createReadStream(path, { highWaterMark: 256 * 1024 });
    res.on('close', () => stream.destroy());
    stream.on('error', (error) => res.destroy(error));
    if (this.mode === 'interrupt') {
      this.interrupted++;
      stream.once('data', (chunk) => {
        res.write(chunk);
        res.destroy();
        stream.destroy();
      });
      return;
    }

    // Leave time for the test to observe the download state on loopback.
    stream.on('data', (chunk) => {
      stream.pause();
      res.write(chunk);
      setTimeout(() => stream.resume(), 3);
    });
    stream.on('end', () => res.end());
  }
}
