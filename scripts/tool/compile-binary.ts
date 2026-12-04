import { distFolder, logServerComp } from "./constants.ts";
import { resolve } from "@jsr/std__path/resolve";
import { spawn, spawnSync, type ChildProcess } from "node:child_process";

export type BinaryInfo = {
	fileName: string;
	filePath: string;
};

export async function compileTask(dev?: boolean): Promise<boolean>;
export async function compileTask(
	dev: true,
	run: true,
): Promise<ChildProcess | false>;
export async function compileTask(
	dev = false,
	run = false,
): Promise<ChildProcess | boolean> {
	const [os, arch] = machineInfo();
	const { filePath } = binaryInfo(os, arch);
	const task = logServerComp
		.task({
			text: run ? "Compiling and starting" : `Compiling ${filePath}`,
		})
		.start();
	//@ts-expect-error we do not care about signature
	const result = await compile(os, arch, dev, run);
	task.end(result ? "completed" : "failed");
	return result;
}

export function binaryInfo(os: string, arch: string): BinaryInfo {
	let fileName = `server-${os}-${arch}`;
	if (os === "windows") fileName += ".exe";
	const filePath = `${distFolder}/${fileName}`;
	return { fileName, filePath };
}

export function machineInfo(): [os: string, arch: string] {
	const proc = spawnSync("go", ["env", "GOOS", "GOARCH"], {
		encoding: "utf-8",
	});
	const output = proc.stdout ? proc.stdout.trim() : "";
	const [os, arch] = output.split("\n");
	return [os || "linux", arch || "amd64"];
}

async function runGo(
	args: string[],
	env: Record<string, string>,
): Promise<boolean> {
	return new Promise((resolvePromise) => {
		const child = spawn("go", args, {
			env,
			stdio: "inherit",
		});
		child.on("close", (code) => {
			resolvePromise(code === 0);
		});
		child.on("error", () => {
			resolvePromise(false);
		});
	});
}

function gitMetadata(): [hash: string, hashLong: string, branch: string] {
	const git = (args: string[]): string => {
		const result = spawnSync("git", args, { encoding: "utf-8" });
		return result.status === 0 && result.stdout
			? result.stdout.trim() || "unknown"
			: "unknown";
	};
	return [
		git(["rev-parse", "--short", "HEAD"]),
		git(["rev-parse", "HEAD"]),
		git(["rev-parse", "--abbrev-ref", "HEAD"]),
	];
}

function linkerValue(value: string): string {
	return JSON.stringify(value);
}

export async function compile(
	os: string,
	arch: string,
	dev?: boolean,
): Promise<boolean>;
export async function compile(
	os: string,
	arch: string,
	dev: true,
	run: true,
): Promise<ChildProcess | false>;
export async function compile(
	os: string,
	arch: string,
	dev = false,
	run = false,
): Promise<ChildProcess | boolean> {
	const { filePath } = binaryInfo(os, arch);

	const env = {
		GOCACHE: resolve(`${distFolder}/cache`),
		...process.env,
	};

	const [hash, hashLong, branch] = gitMetadata();
	const ldflags = [
		`-X=github.com/Mopsgamer/draqun/server/environment.GitHash=${linkerValue(hash)}`,
		`-X=github.com/Mopsgamer/draqun/server/environment.GitHashLong=${linkerValue(hashLong)}`,
		`-X=github.com/Mopsgamer/draqun/server/environment.GitBranch=${linkerValue(branch)}`,
	].join(" ");

	const built = await runGo(
		[
			"build",
			"-tags",
			dev ? "lite" : "prod",
			"-ldflags",
			ldflags,
			"-o",
			filePath,
			".",
		],
		{
			...env,
			GOOS: os,
			GOARCH: arch,
		} as Record<string, string>,
	);
	if (!built) return false;

	if (run) {
		const child = spawn(filePath, [], {
			env: {
				...env,
				GOOS: os,
				GOARCH: arch,
			},
			stdio: "inherit",
		});
		return child;
	}

	return true;
}
