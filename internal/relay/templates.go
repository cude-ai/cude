package relay

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const apiCode = `import { createServer } from "node:http";
import { pathToFileURL } from "node:url";
export function handle(path) {
  return path === "/health" ? { status: 200, body: "ok" } : { status: 404, body: "not found" };
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  createServer((req, res) => {
    const { status, body } = handle(req.url);
    res.writeHead(status, { "content-type": "text/plain" });
    res.end(body);
  }).listen(3000, "127.0.0.1");
}
`
const workerCode = `export default {
  async fetch(request) {
    const ok = new URL(request.url).pathname === "/health";
    return new Response(ok ? "ok" : "not found", { status: ok ? 200 : 404 });
  }
};
`
const apiTest = `import { test } from "node:test";
import assert from "node:assert/strict";
import { handle } from "./index.mjs";
test("health and 404", () => {
  assert.deepEqual(handle("/health"), { status: 200, body: "ok" });
  assert.equal(handle("/other").status, 404);
});
`
const workerTest = `import { test } from "node:test";
import assert from "node:assert/strict";
import worker from "./index.mjs";
test("health and 404", async () => {
  const response = await worker.fetch(new Request("https://example.test/health"));
  assert.equal(response.status, 200);
  assert.equal(await response.text(), "ok");
  assert.equal((await worker.fetch(new Request("https://example.test/other"))).status, 404);
});
`

func scaffold(kind string) map[string]string {
	switch kind {
	case "api":
		return map[string]string{"index.mjs": apiCode, "index.test.mjs": apiTest, "package.json": `{"private":true,"type":"module","scripts":{"start":"node index.mjs","test":"node --test index.test.mjs"}}`, "README.md": "# Node API\n\nUse Node 22+. Run npm test, then npm start. Visit http://127.0.0.1:3000/health.\n"}
	case "worker":
		return map[string]string{"index.mjs": workerCode, "index.test.mjs": workerTest, "package.json": `{"private":true,"type":"module","scripts":{"test":"node --test index.test.mjs","dev":"wrangler dev --local"}}`, "wrangler.toml": "name = \"cude-worker\"\nmain = \"index.mjs\"\ncompatibility_date = \"2026-01-01\"\n", "README.md": "# Cloudflare Worker\n\nUse Node 22+. Run npm test. To preview, install Wrangler and run npm run dev. No cloud resources have been created.\n"}
	}
	return nil
}
func setup(ctx context.Context, o options, p Plan) (string, error) {
	dir, err := os.MkdirTemp(filepath.Join(o.Dir, "jobs"), "setup-")
	if err != nil {
		return "", errors.New("Cannot create the setup directory.")
	}
	defer os.RemoveAll(dir)
	files := scaffold(p.Kind)
	if p.Kind == "explore" || p.Kind == "connected" {
		files = map[string]string{"README.md": "# Review workspace\n\nAgent outputs are drafts. No automatic changes are made to your project.\n"}
	} else if files == nil {
		return "", errors.New("Unknown template.")
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	files["agents.json"] = string(b)
	for name, body := range files {
		if os.WriteFile(filepath.Join(dir, name), []byte(body), 0600) != nil {
			return "", errors.New("Cannot write template files.")
		}
	}
	if p.Kind != "explore" && p.Kind != "connected" {
		node := lookup("node")
		if node == "" {
			return "", errors.New("Template tests require Node.js 22 or later on this machine.")
		}
		sub, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		// Run bundled tests only, never repository scripts or model output.
		cmd := exec.CommandContext(sub, node, "--test", "index.test.mjs")
		isolate(cmd)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin", "TMPDIR=" + dir}
		if err = cmd.Run(); err != nil {
			return "", errors.New("Template tests failed. Check your Node.js 22+ installation.")
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if !repoSegment.MatchString(p.ID) || strings.Contains(p.ID, "..") {
		return "", errors.New("Invalid plan ID.")
	}
	target := filepath.Join(o.Dir, "projects", p.ID)
	if _, err = os.Lstat(target); !os.IsNotExist(err) {
		return "", errors.New("The target already exists. Existing files were preserved.")
	}
	if os.Rename(dir, target) != nil {
		return "", errors.New("Setup failed.")
	}
	return target, nil
}
