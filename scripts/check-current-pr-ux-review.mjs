import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { checkReview } from "./check-pr-ux-review.mjs";

export function currentPullRequest(event, repository, fetchPullRequest = (repo, number) =>
  JSON.parse(execFileSync("gh", ["api", `repos/${repo}/pulls/${number}`], {
    encoding: "utf8", stdio: ["ignore", "pipe", "ignore"],
  }))) {
  const number = event.number ?? event.pull_request?.number;
  const expectedHead = event.pull_request?.head?.sha;
  if (!/^[\w.-]+\/[\w.-]+$/.test(repository ?? "") || !Number.isSafeInteger(number) || number < 1 ||
      !/^[0-9a-f]{40}$/.test(expectedHead ?? "")) {
    throw new Error("Invalid pull request event metadata");
  }
  let current;
  try {
    current = fetchPullRequest(repository, number);
  } catch {
    throw new Error("Unable to fetch current pull request metadata");
  }
  if (current?.head?.sha !== expectedHead) throw new Error("PR head changed; run CI for the current head");
  return current;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const event = JSON.parse(readFileSync(process.argv[2], "utf8"));
    const current = currentPullRequest(event, process.env.GITHUB_REPOSITORY);
    const error = checkReview(current.body, current.head.sha);
    if (error) throw new Error(error);
  } catch (error) {
    console.error(`UX review gate: ${error.message}\nReview the affected journeys and record evidence as described in docs/ux-review.md.`);
    process.exitCode = 1;
  }
}
