// Tests for the checksum and receipt functions in scripts/install.sh. They run
// the script's functions without its main step, so nothing is downloaded.

import { execa } from 'execa';
import * as crypto from 'node:crypto';
import * as fs from 'node:fs';
import * as os from 'node:os';
import * as path from 'node:path';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

const SCRIPT = path.resolve(__dirname, '..', 'scripts', 'install.sh');

// Runs a snippet of bash with every function of install.sh defined. HOME and
// USERPROFILE point into the test's directory by default, so a receipt can
// never land in the developer's own (write_receipt uses USERPROFILE where
// cygpath exists).
const $script = (snippet: string, env: Record<string, string> = {}) =>
  execa({ reject: false, env: { ...process.env, HOME: dir, USERPROFILE: dir, ...env } })('bash', [
    '-c',
    // eval rather than source <(...): macOS's bash 3.2 cannot source a pipe.
    `eval "$(sed 's/^main$//' "${SCRIPT}")"\n${snippet}`,
  ]);

let dir: string;

beforeEach(() => {
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'vf-install-script-'));
});

afterEach(() => {
  fs.rmSync(dir, { recursive: true, force: true });
});

const sha256 = (data: string) => crypto.createHash('sha256').update(data).digest('hex');

describe('verify_checksum', () => {
  const archive = 'vf_Linux_x86_64.tar.gz';

  const verify = (checksums: string) => {
    fs.writeFileSync(path.join(dir, archive), 'archive');
    fs.writeFileSync(path.join(dir, 'checksums.txt'), checksums);
    return $script(`verify_checksum "${dir}/${archive}" "${archive}" "${dir}/checksums.txt"`);
  };

  it('accepts an archive that matches checksums.txt', async () => {
    const result = await verify(`${'0'.repeat(64)}  vf_Darwin_arm64.tar.gz\n${sha256('archive')}  ${archive}\n`);

    expect(result.exitCode).toBe(0);
    expect(result.stdout).toContain('Checksum verified');
  });

  it('rejects an archive that does not match', async () => {
    const result = await verify(`${sha256('something else')}  ${archive}\n`);

    expect(result.exitCode).toBe(1);
    expect(result.stdout).toContain('Checksum mismatch');
  });

  it('rejects an archive that checksums.txt does not list', async () => {
    const result = await verify(`${sha256('archive')}  vf_Linux_arm64.tar.gz\n`);

    expect(result.exitCode).toBe(1);
    expect(result.stdout).toContain('no checksum for');
  });
});

describe('write_receipt', () => {
  // Passed through the environment so no shell quoting stands between the
  // path and write_receipt.
  const writeReceipt = (binary: string) =>
    $script('write_receipt "$VF_TEST_BINARY" v0.368.0', { HOME: dir, VF_TEST_BINARY: binary });

  it.each([
    ['quotes and backslashes', 'odd "dir" \\ name'],
    ['a tab, a newline and a carriage return', 'tab\there\nnewline\rreturn'],
    ['other control characters', 'bell\u0007escape\u001b'],
    ['non-ASCII characters', 'café 目录'],
  ])('writes a receipt vf can parse for a path with %s', async (_, name) => {
    const binary = path.join(dir, name, 'vf');
    const result = await writeReceipt(binary);

    expect(result.exitCode).toBe(0);
    const receipt = JSON.parse(fs.readFileSync(path.join(dir, '.config', 'vf', 'install.json'), 'utf8'));
    expect(receipt).toMatchObject({ method: 'script', path: binary, version: '0.368.0' });
  });

  it('records the Windows form of the path under Git Bash, MSYS or Cygwin', async () => {
    // A stand-in cygpath, as Git Bash provides: -aw maps /c/... to C:\...,
    // and -u passes %USERPROFILE% (a Unix path in this test) through.
    const bin = path.join(dir, 'bin');
    fs.mkdirSync(bin);
    fs.writeFileSync(
      path.join(bin, 'cygpath'),
      [
        '#!/bin/sh',
        'case "$1" in',
        '  -aw) printf \'%s\\n\' "$2" | sed -e \'s#^/c/#C:\\\\#\' -e \'s#/#\\\\#g\' ;;',
        '  -u) printf \'%s\\n\' "$2" ;;',
        '  *) exit 1 ;;',
        'esac',
        '',
      ].join('\n'),
      { mode: 0o755 },
    );
    // Cygwin's $HOME is not %USERPROFILE%, where vf.exe looks for the receipt.
    const profile = path.join(dir, 'profile');
    const result = await $script('write_receipt /c/tools/vf.exe v0.368.0', {
      HOME: path.join(dir, 'cygwin-home'),
      USERPROFILE: profile,
      PATH: `${bin}:${process.env.PATH}`,
    });

    expect(result.exitCode).toBe(0);
    const receipt = JSON.parse(fs.readFileSync(path.join(profile, '.config', 'vf', 'install.json'), 'utf8'));
    expect(receipt.path).toBe('C:\\tools\\vf.exe');
  });
});
