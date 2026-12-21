// Tests for vf's exit codes (internal/output/exitcode.go): each kind of
// failure exits with its own code, in every mode, and in agent mode the JSON
// error says the same code as exit_code. Every failure used to exit 1, so a
// script couldn't tell a mistyped flag from a 404, a timeout or a failed test.
//
//   0 success                    4 not found (404)
//   1 any other failure          5 timed out (--timeout, a wait's --max-wait)
//   2 usage error, nothing sent  6 a test run didn't pass
//   3 not signed in, 401
//
// Uses a local mock API. Requires: go build -o vf ./cmd/vf

import { execa } from 'execa';
import * as http from 'node:http';
import type { AddressInfo } from 'node:net';
import * as path from 'node:path';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

const VF = path.resolve(__dirname, '..', 'vf');

// Mirrors the list in internal/output/agentmode.go.
const AGENT_ENV_VARS = [
  'CLAUDECODE', 'CLAUDE_CODE', 'CURSOR_AGENT', 'CODEX', 'AIDER', 'CLINE',
  'WINDSURF_AGENT', 'GITHUB_COPILOT', 'AMAZON_Q', 'GEMINI_CODE_ASSIST',
  'SRC_CODY', 'FORCE_AGENT_MODE',
];

const waitBody = (statuses: string[]) => ({
  done: !statuses.includes('running'),
  stoppedBy: 'finished',
  waitedSeconds: 3,
  runs: statuses.map((status, i) => ({ runID: `run${i}`, testID: 't', status, totalChecks: 1 })),
});

let server: http.Server;
let serverURL: string;

beforeAll(async () => {
  server = http.createServer((req, res) => {
    req.resume();
    const reply = (status: number, body: object, delayMs = 0) =>
      setTimeout(() => {
        res.writeHead(status, { 'content-type': 'application/json' });
        res.end(JSON.stringify(body));
      }, delayMs);
    // The project ID is in the path or, for a test run wait, the query.
    const project = /\bp-[a-z0-9]+/.exec(req.url ?? '')?.[0] ?? '';
    switch (project) {
      case 'p-401': return reply(401, { statusCode: 401, message: 'Unauthorized' });
      case 'p-404': return reply(404, { statusCode: 404, message: 'Project not found' });
      case 'p-400': return reply(400, { statusCode: 400, message: 'Name is taken' });
      case 'p-500': return reply(500, { statusCode: 500, message: 'Internal server error' });
      case 'p-slow': return reply(200, {}, 3000);
      case 'p-failed': return reply(200, waitBody(['passed', 'failed']));
      case 'p-going': return reply(200, waitBody(['passed', 'running']));
      case 'p-passed': return reply(200, waitBody(['passed', 'passed']));
    }
    return reply(404, { statusCode: 404, message: 'Not found' });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  serverURL = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(async () => {
  await new Promise<void>((resolve) => server.close(() => resolve()));
});

function vf(args: string[], opts: { agentMode: boolean; token?: string; bare?: boolean }) {
  const env: Record<string, string | undefined> = Object.fromEntries(AGENT_ENV_VARS.map((name) => [name, undefined]));
  if (opts.agentMode) env.CLAUDECODE = '1';
  env.VF_TOKEN = opts.token ?? 'vfp_x';
  const extra = opts.bare ? [] : ['--server-url', serverURL, '--no-interactive'];
  return execa({ reject: false, timeout: 20_000, stdin: 'ignore', env, extendEnv: true })(VF, [...args, ...extra]);
}

const wait = (project: string) => ['test', 'run', 'wait', '--project-id', project, '--environment-alias', 'main', '--run-ids', 'run0'];

const cases: Array<[name: string, args: string[], exitCode: number, token?: string]> = [
  ['success', wait('p-passed'), 0],
  ['an unknown flag', ['project', 'list', '--nosuch'], 2],
  ['an unknown command', ['project', 'lsit'], 2],
  ['a missing required flag', ['project', 'get'], 2],
  ['a --body that is not JSON', ['project', 'update', '--project-id', 'p-1', '--body', '{bad'], 2],
  ['an invalid flag value', ['project', 'list', '--output-format', 'xml'], 2],
  ['no credential', ['project', 'get', '--project-id', 'p-1'], 3, ''],
  ['a 401', ['project', 'get', '--project-id', 'p-401'], 3],
  ['a 404', ['project', 'get', '--project-id', 'p-404'], 4],
  ['--timeout running out', ['project', 'get', '--project-id', 'p-slow', '--timeout', '300ms'], 5],
  ['a wait that ran out with runs still going', wait('p-going'), 5],
  ['a test run that failed', wait('p-failed'), 6],
  ['a 400', ['project', 'get', '--project-id', 'p-400'], 1],
  ['a 500', ['project', 'get', '--project-id', 'p-500'], 1],
];

describe('exit codes', () => {
  for (const [name, args, exitCode, token] of cases) {
    it(`${name} exits ${exitCode}, and agent mode's error JSON says so`, async () => {
      const human = await vf([...args, '--agent-mode=false'], { agentMode: false, token });
      expect(human.exitCode, human.stderr).toBe(exitCode);

      const agent = await vf(args, { agentMode: true, token });
      expect(agent.exitCode, agent.stderr).toBe(exitCode);
      if (exitCode !== 0) {
        // The error is the last JSON object on stderr; a wait prints its
        // result to stdout first.
        const envelope = JSON.parse(agent.stderr.slice(agent.stderr.lastIndexOf('\n{') + 1));
        expect(envelope.exit_code, agent.stderr).toBe(exitCode);
      }
    });
  }

  it('-o json errors carry the same code outside agent mode', async () => {
    const result = await vf(['project', 'get', '--project-id', 'p-404', '--agent-mode=false', '-o', 'json'], { agentMode: false });
    expect(result.exitCode).toBe(4);
    expect(JSON.parse(result.stderr).exit_code).toBe(4);
  });

  it('are listed at the end of vf --help', async () => {
    const result = await vf(['--help'], { agentMode: false, bare: true });
    expect(result.exitCode).toBe(0);
    const table = result.stdout.slice(result.stdout.indexOf('Exit Codes:'));
    for (const code of ['0', '1', '2', '3', '4', '5', '6']) expect(table).toMatch(new RegExp(`^  ${code}  \\S`, 'm'));
  });
});
