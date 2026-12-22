#!/usr/bin/env node
// Publish Silta archives and updates.json to the Raiyun bucket.
// Credentials come only from AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY.
// Load them from a private env file with: node --env-file=<file> scripts/publish-release.mjs
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { S3Client, PutObjectCommand, GetObjectCommand } from '@aws-sdk/client-s3';

export const bucket = 'silta-updates';
export const base = 'https://silta-updates.cn-nb2.rains3.com';
const endpoint = 'https://cn-nb2.rains3.com';
const region = 'cn-nb2';
const versionPattern = /^\d+\.\d+\.\d+$/;
const platforms = ['darwin/arm64', 'darwin/amd64', 'linux/amd64'];

const sha = (data) => createHash('sha256').update(data).digest('hex');
const assert = (ok, message) => { if (!ok) throw new Error(message); };

export function archiveName(version, platform) {
  const [goos, arch] = platform.split('/');
  return goos === 'darwin'
    ? `silta-${version}-macos-${arch}.zip`
    : `silta-${version}-linux-${arch}.tar.gz`;
}

export function manifestBody(version, notes, archives) {
  assert(versionPattern.test(version), 'Version must be x.y.z');
  assert(notes.trim(), 'Release notes required');
  const packages = {};
  for (const platform of platforms) {
    const name = archiveName(version, platform);
    const data = archives[platform];
    assert(data && data.length > 0, `Missing ${platform} archive`);
    packages[platform] = {
      url: `${base}/releases/${version}/${name}`,
      size: data.length,
      sha256: sha(data),
      format: platform.startsWith('linux/') ? 'linux-tar.gz' : 'app-zip',
    };
  }
  return { schema: 1, version, notes, packages };
}

function s3() {
  const accessKeyId = process.env.AWS_ACCESS_KEY_ID;
  const secretAccessKey = process.env.AWS_SECRET_ACCESS_KEY;
  assert(accessKeyId && secretAccessKey, 'Set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY in your private env file');
  return new S3Client({
    endpoint, region, forcePathStyle: true,
    credentials: { accessKeyId, secretAccessKey },
    requestChecksumCalculation: 'WHEN_REQUIRED',
    responseChecksumValidation: 'WHEN_REQUIRED',
  });
}

export async function publish(version, notesFile, localPath) {
  assert(versionPattern.test(version), 'Version must be x.y.z');
  const notes = await readFile(notesFile, 'utf8');
  const archives = {};
  for (const platform of platforms) {
    const file = localPath(platform);
    archives[platform] = await readFile(file).catch(() => null);
    assert(archives[platform] && archives[platform].length > 0, `Missing archive ${file}`);
  }
  const manifest = manifestBody(version, notes, archives);
  const body = Buffer.from(`${JSON.stringify(manifest, null, 2)}\n`);
  const client = s3();
  for (const platform of platforms) {
    const pkg = manifest.packages[platform];
    const key = new URL(pkg.url).pathname.slice(1);
    const bytes = archives[platform];
    assert(sha(bytes) === pkg.sha256, `Archive changed: ${key}`);
    let exists = true;
    try {
      const existing = await client.send(new GetObjectCommand({ Bucket: bucket, Key: key }));
      const old = Buffer.from(await existing.Body.transformToByteArray());
      assert(sha(old) === pkg.sha256, `Refusing to overwrite existing ${key}`);
    } catch (error) {
      if (error.name === 'NoSuchKey' || error.$metadata?.httpStatusCode === 404) exists = false;
      else throw error;
    }
    if (!exists) {
      await client.send(new PutObjectCommand({
        Bucket: bucket, Key: key, Body: bytes, ContentType: 'application/octet-stream',
        CacheControl: 'public, max-age=31536000, immutable',
      }));
    }
    const check = await fetch(`${base}/${key}`, { cache: 'no-store' });
    assert(check.ok, `Public archive check failed: ${key} HTTP ${check.status}`);
    assert(sha(Buffer.from(await check.arrayBuffer())) === pkg.sha256, `Public archive mismatch: ${key}`);
  }
  const previous = await fetch(`${base}/updates.json`, { cache: 'no-store' });
  if (previous.ok) {
    const old = await previous.json();
    const cmp = version.split('.').map(Number).reduce((r, n, i) => r || Math.sign(n - Number(old.version.split('.')[i])), 0);
    assert(cmp > 0, `Version ${version} must be newer than published ${old.version}`);
  } else {
    assert(previous.status === 403 || previous.status === 404, `Cannot read existing manifest: HTTP ${previous.status}`);
  }
  await client.send(new PutObjectCommand({
    Bucket: bucket, Key: 'updates.json', Body: body, ContentType: 'application/json',
    CacheControl: 'public, max-age=60, must-revalidate',
  }));
  const final = await fetch(`${base}/updates.json`, { cache: 'no-store' });
  assert(final.ok && sha(Buffer.from(await final.arrayBuffer())) === sha(body), 'Manifest published but public verification failed; inspect bucket before retrying');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const [version, notesFile] = process.argv.slice(2);
  assert(version && notesFile, 'Usage: node scripts/publish-release.mjs <version> <notes file>');
  const root = resolve('desktop/build');
  const dirs = { 'darwin/arm64': 'darwin-arm64', 'darwin/amd64': 'darwin-amd64', 'linux/amd64': 'linux-amd64' };
  publish(version, notesFile, (platform) => resolve(root, dirs[platform], archiveName(version, platform)))
    .then(() => console.log(`Published ${version} to ${base}/updates.json and verified public downloads.`))
    .catch((error) => { console.error(`Publish failed: ${error.name ?? 'Error'}: ${error.message}`); process.exitCode = 1; });
}
