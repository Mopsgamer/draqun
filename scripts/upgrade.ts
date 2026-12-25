import type { TaskStateEnd } from "@jsr/m234__logger";
import { binaryInfo, compile, machineInfo } from "./tool/compile-binary.ts";
import { logProd } from "./tool/constants.ts";
import kill from "tree-kill";
import { compileDist } from "./tool/compile-dist.ts";
import { showHelp } from "./tool/help.ts";
import { readFileSync } from "node:fs";
import { spawn, spawnSync, type ChildProcess } from "node:child_process";

if (
	showHelp({
		name: "upgrade",
		description:
			"Build, run, and upgrade the production server without downtime.",
		usage: "bun run upgrade",
		options: ["-h, --help  Show this help."],
	})
) {
	process.exit(0);
}

const [os, arch] = machineInfo();
const { filePath } = binaryInfo(os, arch);
const pidFile = process.env.PID_FILE || "draqun.pid";
const isWindows = process.platform === "win32";

function readPid(): number | undefined {
	try {
		const raw = readFileSync(pidFile, "utf-8").trim();
		const value = Number.parseInt(raw, 10);
		return Number.isFinite(value) && value > 0 ? value : undefined;
	} catch {
		return undefined;
	}
}

function isAlive(pid: number): boolean {
	try {
		process.kill(pid, 0);
		return true;
	} catch (error) {
		return (error as NodeJS.ErrnoException).code === "EPERM";
	}
}

let child: ChildProcess | undefined;
let pid = 0;

async function startServer(): Promise<void> {
	child = spawn(filePath, [], { stdio: "inherit" });
	pid = child.pid || 0;
	child.on("close", () => {
		if (child?.pid === pid) child = undefined;
	});
}

async function stopTree(targetPid: number): Promise<void> {
	await new Promise((resolve) => {
		kill(targetPid, "SIGTERM", () => resolve(true));
	});
}

async function upgradeRunningServer(): Promise<TaskStateEnd> {
	const currentPid = readPid() ?? pid;
	if (isWindows) {
		if (currentPid > 0) await stopTree(currentPid);
		await startServer();
		return "completed";
	}

	if (currentPid > 0 && isAlive(currentPid)) {
		const result = spawnSync(filePath, ["upgrade"], { stdio: "inherit" });
		if (result.status !== 0) {
			logProd.warn("Upgrade failed, keeping the old version running.");
			return "aborted";
		}
		const newPid = readPid();
		if (newPid) pid = newPid;
		return "completed";
	}

	await startServer();
	return "completed";
}

await compileDist(true, "min");

if (!(await compile(os, arch))) {
	process.exit(1);
}

// If a server is already running, upgrade it once and exit.
const existingPid = readPid();
if (existingPid && isAlive(existingPid) && !isWindows) {
	const result = spawnSync(filePath, ["upgrade"], { stdio: "inherit" });
	process.exit(result.status ?? 1);
}

await startServer();

setInterval(
	() => {
		logProd.task({ text: "Refreshing" }).startRunner(start);
	},
	3 * 60 * 1000,
);

async function start(): Promise<TaskStateEnd> {
	const fetch = spawnSync("git", ["fetch"], { encoding: "utf-8" });

	if (!fetch.stdout || fetch.stdout.length === 0) return "skipped";

	spawnSync("git", ["pull"], { encoding: "utf-8" });

	await compileDist(true, "min");
	if (!(await compile(os, arch))) {
		logProd.warn("Compilation failed, keeping the old version running.");
		return "aborted";
	}

	return await upgradeRunningServer();
}
