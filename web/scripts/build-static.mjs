import { spawnSync } from "node:child_process";
import { readdir, rename } from "node:fs/promises";
import { createRequire } from "node:module";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const project = fileURLToPath(new URL("../", import.meta.url));
const require = createRequire(import.meta.url);
const build = spawnSync(process.execPath, [require.resolve("next/dist/bin/next"), "build", ...process.argv.slice(2)], {
  cwd: project,
  env: { ...process.env, NEXT_EXPORT: "1" },
  stdio: "inherit",
});

if (build.error) throw build.error;
if (build.status !== 0) process.exit(build.status ?? 1);

if (process.platform === "win32") {
  const moved = await fixSegmentPaths(join(project, "out"));
  if (moved > 0) console.log(`Normalized ${moved} static route payloads for client navigation.`);
}

async function fixSegmentPaths(route) {
  let moved = 0;
  for (const entry of await readdir(route, { withFileTypes: true })) {
    if (!entry.isDirectory() || entry.name === "_next") continue;
    const child = join(route, entry.name);
    if (!entry.name.startsWith("__next.")) {
      moved += await fixSegmentPaths(child);
      continue;
    }

    // Next.js 16.2 writes nested segments on Windows but the router always
    // requests the slash-separated segment path as a dot-separated filename.
    for (const file of await readdir(child, { recursive: true, withFileTypes: true })) {
      if (!file.isFile() || !file.name.endsWith(".txt")) continue;
      const source = join(file.parentPath ?? file.path, file.name);
      const target = relative(route, source).split(sep).join(".");
      await rename(source, join(route, target));
      moved++;
    }
  }
  return moved;
}
