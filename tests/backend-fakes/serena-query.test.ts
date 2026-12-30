import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const query = fileURLToPath(new URL("../../scripts/serena-query", import.meta.url));

describe("serena-query", () => {
  it.each([
    { host: "127.0.0.1", port: "24283", result: "local", status: 0 },
    { host: "example.invalid", port: "24283", result: "remote", status: 0 },
    { host: "localhost", port: "24283@example.invalid", result: "", status: 64 },
  ])("limits local credentials for $host and port $port", ({ host, port, result, status }) => {
    const directory = mkdtempSync(join(tmpdir(), "serena-query-"));
    try {
      const executable = (name: string, source: string) => writeFileSync(join(directory, name), source, { mode: 0o755 });
      executable("serena", "#!/usr/bin/env fixture-python\n");
      executable("fixture-python", "#!/bin/sh\ncat >/dev/null\necho X-Serena-Fixture\n");
      executable("curl", `#!/bin/bash
set -eu
[[ "$*" != *X-Serena-Fixture* ]]
if [[ "$*" == *"--header @-"* ]]; then
  [[ "$1" == -q && "$*" == *"--noproxy *"* ]]
  read -r header
  [[ "$header" == X-Serena-Fixture ]]
  kind=local
else
  kind=remote
fi
while [[ "$1" != -o ]]; do shift; done
echo "$kind" > "$2"
echo 200
`);
      const run = spawnSync("bash", [query, "find_symbol", "{}"], {
        encoding: "utf8",
        env: {
          PATH: `${directory}:${process.env.PATH}`,
          TMPDIR: directory,
          SERENA_AUTO_REGISTER: "0",
          SERENA_AUTO_START: "0",
          SERENA_HOST: host,
          SERENA_PORT: port,
        },
      });
      expect(run.status, run.stderr).toBe(status);
      expect(run.stdout.trim()).toBe(result);
    } finally {
      rmSync(directory, { recursive: true, force: true });
    }
  });
});
