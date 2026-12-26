import { spawnSync } from "node:child_process";
import { cp, mkdir, rm } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const deployDir = path.join(root, ".deploy");
const packageRoot = path.join(root, ".deploy-package");
const packageDist = path.join(packageRoot, "dist");
const archivePath = process.argv[2]
  ? path.resolve(process.argv[2])
  : path.join(root, "pitchlab-obfuscated.tar.gz");
const tar = process.platform === "win32" ? "tar.exe" : "tar";

await rm(packageRoot, { recursive: true, force: true });
await mkdir(path.join(packageDist, ".openai"), { recursive: true });
await cp(deployDir, packageDist, { recursive: true });
await cp(
  path.join(root, ".openai", "hosting.json"),
  path.join(packageDist, ".openai", "hosting.json"),
);
await mkdir(path.dirname(archivePath), { recursive: true });
await rm(archivePath, { force: true });

const packed = spawnSync(
  tar,
  ["-C", packageRoot, "-czf", archivePath, "dist"],
  { encoding: "utf8" },
);
if (packed.status !== 0) throw new Error(packed.stderr || "tar failed");

const listing = spawnSync(tar, ["-tzf", archivePath], { encoding: "utf8" });
if (listing.status !== 0) throw new Error(listing.stderr || "tar validation failed");
const entries = listing.stdout.split(/\r?\n/);
for (const required of ["dist/index.html", "dist/.openai/hosting.json"]) {
  if (!entries.includes(required)) throw new Error(`Missing ${required}`);
}
if (entries.some((file) => file === "dist/motion.js" || file === "dist/main.js"))
  throw new Error("Source JavaScript entered the deployment archive.");

await rm(packageRoot, { recursive: true, force: true });
process.stdout.write(`${archivePath}\n`);
