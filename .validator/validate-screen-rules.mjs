#!/usr/bin/env node
// The machine's own screen (adaetum/agent/internal/screen, Go) and the full interface
// (adaetum/agent/web, TypeScript) each decide what counts as a problem. This asks the interface
// about the shared example report and compares its answer with the one the Go test expects, so
// the two cannot drift apart. Run with --write after changing a rule on purpose; then
// `go test ./internal/screen` says what to change in Go.
import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const agent = fileURLToPath(new URL("../adaetum/agent/", import.meta.url));
const { build } = createRequire(`${agent}web/package.json`)("esbuild"); // part of Vite
const { outputFiles } = await build({
  stdin: {
    contents: `export { summarizeAttention } from "./attention"; export { summarizeAppCards } from "./apps"; export { plural } from "./format";`,
    resolveDir: `${agent}web/src/lib`,
  },
  bundle: true, format: "esm", write: false, logLevel: "error",
});
const { summarizeAttention, summarizeAppCards, plural } = await import(`data:text/javascript;base64,${Buffer.from(outputFiles[0].text).toString("base64")}`);

const report = JSON.parse(readFileSync(`${agent}internal/screen/testdata/report.json`, "utf8"));
const { workloads, pods, argoApps, volumes } = report.rke2;
const answer = {
  attention: summarizeAttention(report).map((item) => ({ Critical: item.severity === "critical", Title: item.title, Detail: item.affected })),
  apps: summarizeAppCards(workloads, pods, argoApps, volumes)
    .sort((a, b) => Number(a.healthy) - Number(b.healthy) || Number(a.system) - Number(b.system) || a.name.localeCompare(b.name))
    .map((app) => ({ Name: app.name, Text: app.problem || `${plural(app.instances.length, "instance")} running`, Healthy: app.healthy })),
};
const file = `${agent}internal/screen/testdata/answer.json`;
const text = `${JSON.stringify(answer, null, 1)}\n`;
if (process.argv.includes("--write")) writeFileSync(file, text);
else if (readFileSync(file, "utf8") !== text) {
  console.error("The full interface now judges the example report differently from the machine's screen.");
  console.error("Run: node .validator/validate-screen-rules.mjs --write, then make adaetum/agent/internal/screen agree.");
  process.exit(1);
}
console.log("screen and interface agree on what is a problem");
