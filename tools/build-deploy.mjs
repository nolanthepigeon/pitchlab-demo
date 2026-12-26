import { build, transform } from "esbuild";
import { createHash } from "node:crypto";
import { cp, mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const sourceDir = path.join(root, "dist");
const outputDir = path.join(root, ".deploy");
const stagingDir = path.join(root, ".build", "frontend");
const entryPath = path.join(stagingDir, "entry.js");

await mkdir(outputDir, { recursive: true });
for (const entry of await readdir(outputDir)) {
  await rm(path.join(outputDir, entry), { recursive: true, force: true });
}
await rm(stagingDir, { recursive: true, force: true });
await mkdir(stagingDir, { recursive: true });

await cp(sourceDir, outputDir, {
  recursive: true,
  filter(source) {
    const ext = path.extname(source);
    return ext !== ".js" && ext !== ".map";
  },
});

// Minify CSS files in-place (no source maps), including the integrated V007 portrait stylesheet.
for (const cssName of ["style.css", "motion.css", "app.css", "v007/portrait.css"]) {
  const cssPath = path.join(outputDir, cssName);
  try {
    const raw = await readFile(cssPath, "utf8");
    const min = await transform(raw, { loader: "css", minify: true, sourcemap: false, legalComments: "none" });
    await writeFile(cssPath, min.code, "utf8");
  } catch {}
}

await writeFile(
  entryPath,
  ['import "../../dist/motion.js";', 'import "../../dist/main.js";', ""].join("\n"),
);

const result = await build({
  entryPoints: [entryPath],
  bundle: true,
  write: false,
  format: "iife",
  platform: "browser",
  target: "es2020",
  minify: true,
  mangleProps: undefined,
  legalComments: "none",
  sourcemap: false,
  charset: "utf8",
  logLevel: "warning",
});

const bundle = result.outputFiles[0].text;
const version = createHash("sha256").update(bundle).digest("hex").slice(0, 12);
const bundleName = `app.${version}.js`;
await writeFile(path.join(outputDir, bundleName), bundle);

const indexPath = path.join(outputDir, "index.html");
const html = await readFile(indexPath, "utf8");
if (!html.includes("v007/portrait.css")) {
  throw new Error("BUILD_SURFACE_DRIFT: dist/index.html must retain v007/portrait.css binding");
}
const cleaned = html.replace(
  /<script\b[^>]*\bsrc=["'](?:motion|main)\.js[^>]*><\/script>\s*/g,
  "",
);
if (cleaned === html) throw new Error("Expected source script tags were not found.");
const outputHtml = cleaned
  .replace(/\?v=2026\d+[a-z]?/g, `?v=${version}`)
  .replace(/<\/body>/i, `<script src="${bundleName}" defer></script>\n</body>`);
await writeFile(indexPath, outputHtml);

const files = await readdir(outputDir, { recursive: true });
const maps = files.filter((f) => f.endsWith(".map"));
if (maps.length > 0) throw new Error(`Source maps must not be emitted: ${maps.join(", ")}`);
const javascript = files.filter((file) => file.endsWith(".js"));
if (javascript.length !== 1 || javascript[0] !== bundleName) {
  throw new Error(`Unexpected JavaScript files: ${javascript.join(", ")}`);
}

// Verify client request-envelope wiring & V007 portrait asset before sealing surface-readback.json.
const apiSrc = await readFile(path.join(sourceDir, "api.js"), "utf8");
const engineSrc = await readFile(path.join(sourceDir, "engine.js"), "utf8");
if (
  !apiSrc.includes("setEnvelopeProvider") ||
  !apiSrc.includes("X-PitchLab-Execution-Epoch") ||
  !apiSrc.includes("X-PitchLab-Route-Token") ||
  !engineSrc.includes("X-PitchLab-Client-Envelope") ||
  !engineSrc.includes("pitchlab-client-envelope-v5|")
) {
  throw new Error("BUILD_ENVELOPE_DRIFT: frontend client request envelope and execution epoch signing must remain wired");
}

const v007PortraitSha = createHash("sha256").update(await readFile(path.join(outputDir, "v007", "portrait.css"))).digest("hex");
const indexOutSha = createHash("sha256").update(await readFile(indexPath)).digest("hex");
const appBundleSha = createHash("sha256").update(bundle).digest("hex");
const readbackSeed = [
  "pitchlab-surface-readback-v3",
  bundleName,
  appBundleSha,
  indexOutSha,
  v007PortraitSha,
].join("|");
const readbackDoc = {
  schema_version: "pitchlab.surface-readback.v3",
  record_owner: "build:frontend-deploy",
  fence_state: "ACTIVE",
  app_bundle: bundleName,
  app_bundle_sha256: appBundleSha,
  index_html_sha256: indexOutSha,
  v007_portrait_sha256: v007PortraitSha,
  readback_sha256: createHash("sha256").update(readbackSeed).digest("hex"),
};
await writeFile(path.join(outputDir, "surface-readback.json"), JSON.stringify(readbackDoc, null, 2) + "\n", "utf8");

await rm(stagingDir, { recursive: true, force: true });

process.stdout.write(
  JSON.stringify(
    {
      outputDir,
      bundle: bundleName,
      bundleBytes: Buffer.byteLength(bundle),
      readbackSha256: readbackDoc.readback_sha256,
      files: files.length + 1,
      sourcemaps: 0,
    },
    null,
    2,
  ) + "\n",
);
