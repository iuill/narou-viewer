import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";
import { parse } from "yaml";

const repositoryRoot = fileURLToPath(new URL("../../", import.meta.url));
const independentAuditCondition = [
  "$",
  "{{ !cancelled() && steps.install_dependencies_for_audit.outcome == 'success' }}",
].join("");
const applicationConcurrencyGroup = [
  "ci",
  ["$", "{{ github.workflow }}"].join(""),
  ["$", "{{ github.event_name }}"].join(""),
  ["$", "{{ github.event_name == 'pull_request' && github.ref || github.sha }}"].join(""),
].join("-");
const pullRequestCancellation = ["$", "{{ github.event_name == 'pull_request' }}"].join("");

type WorkflowConcurrency = {
  group?: string;
  "cancel-in-progress"?: boolean | string;
};

type WorkflowStep = {
  id?: string;
  if?: string;
  name?: string;
  run?: string;
};

type WorkflowJob = {
  if?: string;
  strategy?: { matrix?: { project: string[]; shard: number[] } };
  name?: string;
  needs?: string | string[];
  steps?: WorkflowStep[];
  concurrency?: WorkflowConcurrency;
};

type BranchTrigger = {
  branches?: string[];
  paths?: string[];
};

type Workflow = {
  concurrency?: WorkflowConcurrency;
  jobs: Record<string, WorkflowJob>;
  on?: {
    pull_request?: BranchTrigger;
    push?: BranchTrigger;
    schedule?: unknown;
    workflow_dispatch?: unknown;
  };
  permissions?: Record<string, string>;
};

function readWorkflow(fileName: string): Workflow {
  return parse(readFileSync(`${repositoryRoot}.github/workflows/${fileName}`, "utf8")) as Workflow;
}

describe("dependency-audit.yml", () => {
  it("runs every audit after dependency installation even if an earlier audit fails", () => {
    const auditSteps = readWorkflow("dependency-audit.yml").jobs["dependency-audit"].steps ?? [];
    const installStep = auditSteps.find((step) => step.id === "install_dependencies_for_audit");
    const commands = auditSteps.filter((step) => step.run?.startsWith("bun run audit:"));

    expect(installStep?.run).toBe("bun run install:locked");
    expect(commands).toHaveLength(4);
    for (const step of commands) {
      expect(step.if).toBe(independentAuditCondition);
    }
  });

  it("preserves pull request, main push, manual, and weekly audit entry points", () => {
    const workflow = readWorkflow("dependency-audit.yml");

    expect(Object.keys(workflow.on ?? {}).sort()).toEqual([
      "pull_request",
      "push",
      "schedule",
      "workflow_dispatch",
    ]);
    expect(workflow.on?.pull_request?.branches).toEqual(["main"]);
    expect(workflow.on?.push?.branches).toEqual(["main"]);
  });
});

describe("dependency-review.yml", () => {
  it("reviews dependency changes in both Go services and the web workspace", () => {
    const paths = readWorkflow("dependency-review.yml").on?.pull_request?.paths;

    expect(paths).toEqual(expect.arrayContaining([
      "apps/**/go.mod",
      "apps/**/go.sum",
      "services/**/go.mod",
      "services/**/go.sum",
      "apps/**/package.json",
      "bun.lock",
    ]));
  });
});

describe("ci.yml application workflow", () => {
  it("handles only main pull requests, main pushes, and manual dispatch", () => {
    const workflow = readWorkflow("ci.yml");

    expect(Object.keys(workflow.on ?? {}).sort()).toEqual([
      "pull_request",
      "push",
      "workflow_dispatch",
    ]);
    expect(workflow.on?.pull_request?.branches).toEqual(["main"]);
    expect(workflow.on?.push?.branches).toEqual(["main"]);
  });

  it("cancels superseded pull requests while keeping different main commits independent", () => {
    const workflow = readWorkflow("ci.yml");

    expect(workflow.concurrency?.group).toBe(applicationConcurrencyGroup);
    expect(workflow.concurrency?.["cancel-in-progress"]).toBe(pullRequestCancellation);
  });

  it("serializes publication of the same commit without cancelling an active publication", () => {
    const publish = readWorkflow("ci.yml").jobs["publish-app-images"];

    expect(publish.concurrency).toEqual({
      group: ["publish-app-images-", "$", "{{ github.sha }}"].join(""),
      "cancel-in-progress": false,
    });
  });

  it("keeps auxiliary checks outside application jobs", () => {
    const { jobs } = readWorkflow("ci.yml");

    expect(jobs["dependency-audit"]).toBeUndefined();
    expect(jobs["repository-size"]).toBeUndefined();

    const serviceCommands = ["viewer-api-go", "novel-fetcher"].flatMap((jobName) =>
      (jobs[jobName].steps ?? []).map((step) => step.run ?? ""),
    );
    expect(serviceCommands.some((command) => command.includes("bun run audit:"))).toBe(false);
  });

  it.each([
    ["e2e-pc", "pc-xga"],
    ["e2e-iphone", "iphone-16e"],
  ])("runs both %s shards after the web build and preserves the required check", (id, project) => {
    const { jobs } = readWorkflow("ci.yml");
    const job = jobs[id];
    const checkId = `${id}-check`;
    const check = jobs[checkId];
    expect(job.needs).toBe("viewer-web-build");
    const shards = job.strategy?.matrix?.shard ?? [];
    expect(shards.length).toBeGreaterThan(1);
    expect(job.strategy?.matrix).toEqual({
      project: [project],
      shard: shards.map((_, index) => index + 1),
    });

    const commands = (job.steps ?? []).map((step) => step.run ?? "");
    expect(
      commands.filter((command) => command === "bash ./scripts/wait-and-download-artifact.sh"),
    ).toHaveLength(2);
    expect(commands.join("\n")).toContain(
      ["--project=$", "{{ matrix.project }} --shard=$", "{{ matrix.shard }}/$", "{{ strategy.job-total }}"].join(""),
    );
    expect(check.name).toBe(`E2E (${project})`);
    expect(check.needs).toBe(id);
    expect(check.if).toBe("always()");
    expect(check.steps?.[0].run).toBe(['test "${{ needs.', id, '.result }}" = success'].join(""));
    expect(jobs["publish-app-images"].needs).toContain(checkId);
  });

  it("runs the normal API contract suite once in its dedicated job", () => {
    const { jobs } = readWorkflow("ci.yml");
    expect(jobs["api-contract"].needs).toBeUndefined();
    const apiContractCommands = (jobs["api-contract"].steps ?? []).map(
      (step) => step.run ?? "",
    );

    expect(
      apiContractCommands.filter((command) => command.includes("bun run test:api-contract")),
    ).toEqual([
      "bun run test:api-contract",
      "bun run test:api-contract tests/api-contract/cases/zz-fetcher-mutating.test.ts",
    ]);

    for (const [jobName, job] of Object.entries(jobs)) {
      const commands = (job.steps ?? []).map((step) => step.run ?? "");

      if (jobName !== "api-contract") {
        expect(commands.some((command) => command.includes("bun run test:api-contract"))).toBe(
          false,
        );
      }
      expect(commands.some((command) => command.includes("verify:api-go:contract"))).toBe(false);
    }
  });
});

describe("repository-size.yml", () => {
  it("isolates the PR-only report and its write permission", () => {
    const workflow = readWorkflow("repository-size.yml");

    expect(Object.keys(workflow.on ?? {})).toEqual(["pull_request"]);
    expect(workflow.on?.pull_request?.branches).toEqual(["main"]);
    expect(workflow.permissions).toEqual({
      contents: "read",
      "pull-requests": "write",
    });
    expect(workflow.jobs["repository-size"]?.name).toBe("Repository size report");
  });
});

describe("security-audit.yml", () => {
  it("does not duplicate dependency auditing", () => {
    expect(readWorkflow("security-audit.yml").jobs["dependency-audit"]).toBeUndefined();
  });
});
