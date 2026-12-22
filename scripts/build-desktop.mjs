import { cpSync, existsSync, mkdirSync, readdirSync, rmSync, statSync } from "node:fs";
import path from "node:path";
import { execSync } from "node:child_process";

const root = process.cwd();
const isWin = process.platform === "win32";

function cleanDirExceptKeep(dir) {
  mkdirSync(dir, { recursive: true });
  for (const entry of readdirSync(dir)) {
    if (entry === ".keep") continue;
    rmSync(path.join(dir, entry), { recursive: true, force: true });
  }
}

console.log("1/4 Building React frontend...");
execSync("npm run build:frontend", { stdio: "inherit", cwd: root });

const distSrc = path.join(root, "frontend", "dist");
const distDst = path.join(root, "backend", "cmd", "desktop", "frontend_dist");
cleanDirExceptKeep(distDst);
cpSync(distSrc, distDst, { recursive: true });

console.log("2/4 Bundling lean harness skills into desktop binary...");
const skillsSrc = path.join(root, ".agents", "skills");
const skillsDst = path.join(root, "backend", "internal", "skills", "bundled");
cleanDirExceptKeep(skillsDst);

if (existsSync(skillsSrc)) {
  const allowedSubdirs = new Set(["reference", "references", "subskills", "docs"]);
  const allowedExts = new Set([".md", ".txt", ".json"]);
  for (const skillName of readdirSync(skillsSrc)) {
    const sDir = path.join(skillsSrc, skillName);
    if (skillName.startsWith(".") || !statSync(sDir).isDirectory()) continue;
    const skillMd = path.join(sDir, "SKILL.md");
    if (!existsSync(skillMd)) continue;

    const dstSkillDir = path.join(skillsDst, skillName);
    mkdirSync(dstSkillDir, { recursive: true });
    cpSync(skillMd, path.join(dstSkillDir, "SKILL.md"));

    for (const sub of allowedSubdirs) {
      const subSrc = path.join(sDir, sub);
      if (!existsSync(subSrc) || !statSync(subSrc).isDirectory()) continue;
      cpSync(subSrc, path.join(dstSkillDir, sub), {
        recursive: true,
        filter: (src) =>
          statSync(src).isDirectory() || allowedExts.has(path.extname(src).toLowerCase()),
      });
    }
  }
}

console.log("3/4 Building standalone desktop executable...");
const outName = isWin ? "AgentHarness.exe" : "AgentHarness";
const outPath = path.join(root, "bin", outName);
mkdirSync(path.dirname(outPath), { recursive: true });
const ldflags = isWin ? '-ldflags="-H windowsgui -s -w"' : '-ldflags="-s -w"';
execSync(`go build ${ldflags} -o "${outPath}" ./cmd/desktop`, {
  stdio: "inherit",
  cwd: path.join(root, "backend"),
});

console.log(`4/4 Desktop app built at ${outPath}`);
