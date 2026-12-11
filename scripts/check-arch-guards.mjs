import fs from "node:fs";
import path from "node:path";

const root = process.cwd();
const errors = [];

const pkgPath = path.join(root, "web", "package.json");
if (fs.existsSync(pkgPath)) {
  const pkg = JSON.parse(fs.readFileSync(pkgPath, "utf8"));
  const allDeps = { ...(pkg.dependencies || {}), ...(pkg.devDependencies || {}) };
  const bannedDeps = [
    "antd",
    "@ant-design/icons",
    "@ant-design/x",
    "react-aria-components",
    "tldraw",
    "streamdown",
    "@streamdown/code",
    "three",
    "@react-three/fiber",
    "@mediapipe/tasks-vision",
    "@ffmpeg/ffmpeg",
    "pixi.js",
    "pixi-live2d-display",
    "mammoth",
    "idb",
  ];
  for (const dep of bannedDeps) {
    if (dep in allDeps) {
      errors.push(`Forbidden dependency found in web/package.json: ${dep}`);
    }
  }
}

function walk(dir, exts, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name === "dist" || entry.name === ".git") continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, exts, out);
    else if (exts.includes(path.extname(entry.name))) out.push(full);
  }
  return out;
}

for (const file of walk(path.join(root, "web", "src"), [".css"])) {
  const content = fs.readFileSync(file, "utf8");
  if (/!important/.test(content)) {
    errors.push(`Forbidden !important rule in ${path.relative(root, file)}`);
  }
}

for (const file of walk(path.join(root, "web", "src"), [".ts", ".tsx"])) {
  const content = fs.readFileSync(file, "utf8");
  if (/from\s+['"](?:antd|@ant-design\/|tldraw|react-aria-components)/.test(content)) {
    errors.push(`Forbidden UI library import in ${path.relative(root, file)}`);
  }
}

const secretPat = /(sk-[A-Za-z0-9]{24,}|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{24,}|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----)/;
for (const file of [
  ...walk(path.join(root, "backend"), [".go", ".json", ".yaml", ".yml"]),
  ...walk(path.join(root, "web", "src"), [".ts", ".tsx", ".json"]),
]) {
  const content = fs.readFileSync(file, "utf8");
  if (secretPat.test(content)) {
    errors.push(`Possible hardcoded secret in ${path.relative(root, file)}`);
  }
}

if (errors.length > 0) {
  console.error("Architecture guard checks failed:\n- " + errors.join("\n- "));
  process.exit(1);
}
console.log("Architecture guard checks passed.");
