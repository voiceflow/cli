// Tests for the one JSON shape every error has (internal/output/envelope.go),
// in agent mode and with -o json, whether vf found the problem itself or the
// API answered with it.
//
// An API error used to be its response body with vf's keys mixed in, so the
// top-level keys were whatever the API sent, and vf's status_code sat next to
// the body's own statusCode: "statusCode": 422 beside "status_code": 400 on
// every validation failure the API answers with HTTP 400. Local errors had
// their own keys, and with -o json outside agent mode they were plain text.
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

// Keys every error has, and the only other keys the envelope itself uses.
const ALWAYS = ['error', 'error_type', 'exit_code', 'message', 'hints'];
const SOMETIMES = ['explanation', 'details', 'docs_url', 'status_code', 'body'];

let server: http.Server;
let serverURL: string;

beforeAll(async () => {
  server = http.createServer((req, res) => {
    req.resume();
    const reply = (status: number, body: object) => {
      res.writeHead(status, { 'content-type': 'application/json' });
      res.end(JSON.stringify(body));
    };
    const url = req.url ?? '';
    if (url.includes('/transcript')) {
      // What the API sends for --take 0: HTTP 400, and 422 in the body.
      return reply(400, {
        message: 'Validation failed',
        details: [{ code: 'too_small', message: 'Too small: expected number to be >=1', path: ['take'] }],
        statusCode: 422,
        statusText: 'Unprocessable Entity',
      });
    }
    if (url.includes('/environment')) {
      return reply(400, { error: 'Bad Request', message: "Alias 'staging' is already in use by another environment", statusCode: 400 });
    }
    return reply(404, { message: 'Project not found', statusCode: 404, statusText: 'Not Found', path: '/v1/x', timestamp: '2026-11-30T00:00:00Z' });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  serverURL = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(async () => {
  await new Promise<void>((resolve) => server.close(() => resolve()));
});

function vf(args: string[], opts: { agentMode: boolean; token?: string }) {
  const env: Record<string, string | undefined> = Object.fromEntries(AGENT_ENV_VARS.map((name) => [name, undefined]));
  if (opts.agentMode) env.CLAUDECODE = '1';
  env.VF_TOKEN = opts.token ?? 'vfp_x';
  return execa({ reject: false, timeout: 20_000, stdin: 'ignore', env, extendEnv: true })(VF, [
    ...args,
    '--server-url', serverURL,
    '--no-interactive',
  ]);
}

const cases: Array<[name: string, args: string[], token?: string]> = [
  ['an API validation error', ['transcript', 'search', '--project-id', 'p1', '--take', '0']],
  ['an API error whose body has its own "error"', ['environment', 'list', '--project-id', 'p1']],
  ['an API 404', ['project', 'get', '--project-id', 'p1']],
  ['a missing flag', ['project', 'get']],
  ['an unknown flag', ['project', 'get', '--nosuch']],
  ['an invalid flag value', ['agent', 'update', '--project-id', 'p', '--environment-alias', 'main', '--llm', 'not json', '--dry-run']],
  ['a bad --body', ['project', 'update', '--project-id', 'p1', '--body', '{bad']],
  ['no credential', ['project', 'get', '--project-id', 'p1'], ''],
];

describe('every error has one JSON shape', () => {
  for (const [name, args, token] of cases) {
    for (const mode of ['agent mode', '-o json'] as const) {
      it(`${name}, in ${mode}`, async () => {
        const result = mode === 'agent mode'
          ? await vf(args, { agentMode: true, token })
          : await vf([...args, '--agent-mode=false', '-o', 'json'], { agentMode: false, token });

        expect(result.exitCode).not.toBe(0);
        const envelope = JSON.parse(result.stderr);
        for (const key of ALWAYS) expect(envelope, `${key} in\n${result.stderr}`).toHaveProperty(key);
        for (const key of Object.keys(envelope)) expect([...ALWAYS, ...SOMETIMES], `unexpected key ${key}`).toContain(key);
        expect(typeof envelope.error).toBe('string');
        expect(typeof envelope.message).toBe('string');
        expect(Array.isArray(envelope.hints)).toBe(true);
        expect(envelope.exit_code).toBe(result.exitCode);
      });
    }
  }
});

describe('malformed JSON input', () => {
  // These said "Go value of type components.StableProjectUpdateRequest",
  // "int64", or "error unmarshalling json response body" for the user's own
  // flag value, and never which field was wrong.
  const inputs: Array<[args: string[], error: string, type: string]> = [
    [['transcript', 'search', '--project-id', 'p1', '--body', '{"take":"ten"}'], 'invalid --body: take should be a whole number, not "ten"', 'invalid_body'],
    [['project', 'update', '--project-id', 'p1', '--body', '[1,2]'], 'invalid --body: it should be an object, not a list', 'invalid_body'],
    [['document', 'create-text', '--project-id', 'p1', '--environment-alias', 'main', '--max-chunk-size', 'big'], 'invalid value for --max-chunk-size: it isn\'t JSON', 'invalid_flag_value'],
    [['document', 'create-text', '--project-id', 'p1', '--environment-alias', 'main', '--max-chunk-size', '{"a":1}'], 'invalid value for --max-chunk-size: it isn\'t any of the forms --max-chunk-size takes', 'invalid_flag_value'],
  ];
  for (const [args, error, type] of inputs) {
    it(`${args.at(-2)} ${args.at(-1)}: ${error}`, async () => {
      const result = await vf([...args, '--dry-run'], { agentMode: true });
      expect(result.exitCode).toBe(2);
      const envelope = JSON.parse(result.stderr);
      expect(envelope.error).toBe(error);
      expect(envelope.error_type).toBe(type);
      expect(JSON.stringify(envelope.hints)).toMatch(/takes (an object|JSON, one of: string \| number)/);
      for (const internal of ['Go value', 'response body', 'union types', 'components.', 'int64']) {
        expect(result.stderr).not.toContain(internal);
      }
    });
  }
});

describe('an API error', () => {
  it('has one status code, the HTTP status, and keeps the body as the API sent it', async () => {
    const result = await vf(['transcript', 'search', '--project-id', 'p1', '--take', '0'], { agentMode: true });
    const envelope = JSON.parse(result.stderr);

    expect(envelope.status_code).toBe(400);
    expect(envelope).not.toHaveProperty('statusCode');
    expect(envelope).not.toHaveProperty('statusText');
    expect(envelope.body).toMatchObject({ statusCode: 422, statusText: 'Unprocessable Entity', message: 'Validation failed' });
    expect(envelope.error_type).toBe('validation_error');
    expect(envelope.message).toBe('Validation failed');
    expect(envelope.details).toEqual([
      expect.objectContaining({ field: 'take', message: 'Too small: expected number to be >=1', code: 'too_small' }),
    ]);
  });

  it('names the flag a refused field is set with, and the headline, as human mode does', async () => {
    const args = ['transcript', 'search', '--project-id', 'p1', '--take', '0'];
    const human = await vf([...args, '--agent-mode=false'], { agentMode: false });
    expect(human.stderr).toContain("Couldn't search transcripts | HTTP 400 Bad Request");
    expect(human.stderr).toContain('take: Too small: expected number to be >=1 (--take)');

    const envelope = JSON.parse((await vf(args, { agentMode: true })).stderr);
    expect(envelope.error).toBe("Couldn't search transcripts · HTTP 400 Bad Request");
    expect(envelope.details[0]).toMatchObject({ field: 'take', flag: '--take' });
  });

  it('puts the headline in error, not the body\'s "Bad Request"', async () => {
    const result = await vf(['environment', 'list', '--project-id', 'p1'], { agentMode: true });
    const envelope = JSON.parse(result.stderr);

    expect(envelope.error).toMatch(/^Couldn't .* · HTTP 400 Bad Request$/);
    expect(envelope.message).toBe("Alias 'staging' is already in use by another environment");
    expect(envelope.body.error).toBe('Bad Request');
  });

  it('keeps path and timestamp out of the top level', async () => {
    const result = await vf(['project', 'get', '--project-id', 'p1'], { agentMode: true });
    const envelope = JSON.parse(result.stderr);

    expect(envelope).not.toHaveProperty('path');
    expect(envelope).not.toHaveProperty('timestamp');
    expect(envelope.body).toMatchObject({ path: '/v1/x', timestamp: '2026-11-30T00:00:00Z' });
  });

  it('leaves <value> unescaped', async () => {
    const result = await vf(['project', 'get'], { agentMode: true });
    expect(result.stderr).toContain('<value>');
    expect(result.stderr).not.toContain('\\u003c');
  });
});
