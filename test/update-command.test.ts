// Tests for `vf update` (internal/cli/update.go). The binary these tests run
// is a source build, so it reports itself as a development build and makes no
// network request; internal/update covers the install channels.
//
// Requires the CLI binary at the repo root: go build -o vf ./cmd/vf

import { execa } from 'execa';
import * as path from 'node:path';
import { describe, expect, it } from 'vitest';

const VF = path.resolve(__dirname, '..', 'vf');
const $vf = (args: string[]) => execa({ reject: false, stdin: 'ignore' })(VF, args);

describe('vf update', () => {
  it('is registered on the root command', async () => {
    const result = await $vf(['update', '--help']);

    expect(result.exitCode).toBe(0);
    expect(result.stdout).toContain('--check');
  });

  it('reports a source build as a development build without changing anything', async () => {
    const result = await $vf(['update', '--check', '--output-format', 'json']);

    expect(result.exitCode).toBe(0);
    expect(JSON.parse(result.stdout)).toMatchObject({
      installMethod: 'dev',
      updateAvailable: false,
      executable: VF,
    });
  });
});
