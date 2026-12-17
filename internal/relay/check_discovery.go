package relay

import (
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var invalidInventory = errors.New("Cannot read the repository inventory at this commit. Check the mapped clone and package manifests.")
var testFile = regexp.MustCompile(`(^test_.*\.py$|_test\.(go|py|dart)$|\.(test|spec|cy)\.[cm]?[jt]sx?$|Test\.java$|Tests?\.cs$)`)
var scriptName = regexp.MustCompile(`^(lint|typecheck|type-check|check|verify|build|test|e2e|format:check|coverage)(:[a-zA-Z0-9._-]{1,48})?$`)

var markers = map[string]string{
	"go.mod": "Go", "go.sum": "Go", "go.work": "Go",
	"package.json": "Node.js", "package-lock.json": "npm", "npm-shrinkwrap.json": "npm", "yarn.lock": "Yarn", "pnpm-lock.yaml": "pnpm", "pnpm-workspace.yaml": "pnpm", "bun.lock": "Bun", "bun.lockb": "Bun",
	"tsconfig.json": "TypeScript", "pyproject.toml": "Python", "requirements.txt": "Python", "setup.py": "Python", "pytest.ini": "pytest", "uv.lock": "uv", "poetry.lock": "Poetry",
	"pom.xml": "Maven", "build.gradle": "Gradle", "build.gradle.kts": "Gradle", "Cargo.toml": "Rust", "Cargo.lock": "Rust",
	"Dockerfile": "Docker", "pubspec.yaml": "Dart", "Gemfile": "Ruby", "composer.json": "PHP", "Makefile": "Make",
	"README.md": "Documentation", "CONTRIBUTING.md": "Documentation",
}
var configFile = regexp.MustCompile(`^(vite|vitest|jest|playwright|cypress|eslint|prettier)\.config\.[cm]?[tj]s$`)
var jsTools = map[string]string{"react": "React", "typescript": "TypeScript", "vite": "Vite", "vitest": "Vitest", "jest": "Jest", "@playwright/test": "Playwright", "cypress": "Cypress", "eslint": "ESLint", "prettier": "Prettier", "next": "Next.js"}

type manifest struct {
	PackageManager                string
	Scripts                       map[string]string
	Dependencies, DevDependencies map[string]json.RawMessage
}
type moduleFacts struct {
	files       map[string]bool
	node        *manifest
	pythonTests bool
}

func (m *moduleFacts) manager() (string, bool) {
	if m.node != nil && m.node.PackageManager != "" {
		manager, _, _ := strings.Cut(m.node.PackageManager, "@")
		switch manager {
		case "npm", "pnpm", "yarn", "bun":
			return manager, true
		}
		return "", true
	}
	var result string
	for file, manager := range map[string]string{"yarn.lock": "yarn", "pnpm-lock.yaml": "pnpm", "pnpm-workspace.yaml": "pnpm", "package-lock.json": "npm", "npm-shrinkwrap.json": "npm", "bun.lock": "bun", "bun.lockb": "bun"} {
		if m.files[file] {
			if result != "" && result != manager {
				return "", true
			}
			result = manager
		}
	}
	return result, result != ""
}

func discoverProfile(g bundleGit, branch, commit string) (CheckProfile, error) {
	p := CheckProfile{Branch: branch, Commit: commit, Tools: []string{}, Suggested: []CheckStep{}}
	listing, err := g.run("", "ls-tree", "-rz", "--long", commit)
	if err != nil {
		return p, invalidInventory
	}
	mods := map[string]*moduleFacts{}
	module := func(dir string) *moduleFacts {
		if mods[dir] == nil {
			mods[dir] = &moduleFacts{files: map[string]bool{}}
		}
		return mods[dir]
	}
	seen := map[string]bool{}
	var inputs []string
	var pyTests []string
	total, manifests := 0, 0
	for _, entry := range strings.Split(listing, "\x00") {
		if entry == "" {
			continue
		}
		meta, file, ok := strings.Cut(entry, "\t")
		v := strings.Fields(meta)
		if !ok || len(v) != 4 || !revisionID.MatchString(v[2]) {
			return p, invalidInventory
		}
		if v[1] != "blob" || v[0] != "100644" && v[0] != "100755" {
			continue
		}
		dir, name := path.Split(file)
		dir = path.Clean(dir)
		skip := false
		for _, part := range strings.Split(dir, "/") {
			switch part {
			case "vendor", "node_modules", ".venv", "dist", "target", "__pycache__":
				skip = true
			}
		}
		if skip {
			continue
		}
		tool := markers[name]
		if config := configFile.FindStringSubmatch(name); config != nil {
			tool = jsTools[config[1]]
			if config[1] == "playwright" {
				tool = "Playwright"
			}
		}
		switch path.Ext(name) {
		case ".csproj", ".sln":
			tool = ".NET"
		case ".tf":
			tool = "Terraform"
		}
		if testFile.MatchString(name) {
			inputs = append(inputs, entry)
			p.Tests++
			if strings.HasSuffix(name, ".py") {
				pyTests = append(pyTests, dir)
			}
		}
		if tool == "" {
			continue
		}
		if !validDirectory(dir) {
			return p, invalidInventory
		}
		inputs = append(inputs, entry)
		seen[tool] = true
		m := module(dir)
		m.files[name] = true
		if name != "package.json" {
			continue
		}
		size, e := strconv.Atoi(v[3])
		manifests++
		total += size
		if e != nil || size < 1 || size > 512<<10 || total > 2<<20 || manifests > 256 {
			return p, profileLimit
		}
		body, e := g.run("", "cat-file", "blob", v[2])
		if e != nil || len(body) != size || json.Unmarshal([]byte(body), &m.node) != nil || m.node == nil {
			return p, invalidInventory
		}
		for dep, label := range jsTools {
			if m.node.Dependencies[dep] != nil || m.node.DevDependencies[dep] != nil {
				seen[label] = true
			}
		}
	}
	// Test paths inform the nearest Python package, never a sibling package.
	for _, dir := range pyTests {
		for {
			if m := mods[dir]; m != nil && (m.files["pyproject.toml"] || m.files["requirements.txt"] || m.files["setup.py"] || m.files["pytest.ini"]) {
				m.pythonTests = true
				break
			}
			if dir == "." {
				break
			}
			dir = path.Dir(dir)
		}
	}
	var dirs []string
	for dir := range mods {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		m := mods[dir]
		add := func(name string, required bool, bin string, args ...string) {
			p.Suggested = append(p.Suggested, CheckStep{name, dir, bin, args, required})
		}
		if m.files["go.mod"] {
			add("Go vet", true, "go", "vet", "./...")
			add("Go tests", true, "go", "test", "./...")
			add("Race detection", false, "go", "test", "-race", "./...")
		}
		if m.pythonTests || m.files["pytest.ini"] {
			add("Python tests", true, "python", "-m", "pytest")
		}
		if m.files["Cargo.toml"] {
			if m.files["Cargo.lock"] {
				add("Rust tests", true, "cargo", "test", "--locked")
			} else {
				add("Rust tests", true, "cargo", "test")
			}
		}
		if m.files["pom.xml"] {
			add("Maven tests", true, "mvn", "test")
		}
		if m.files["build.gradle"] || m.files["build.gradle.kts"] {
			add("Gradle tests", true, "gradle", "test")
		}
		if m.node == nil {
			continue
		}
		manager, owner := "npm", dir
		for {
			if candidate := mods[owner]; candidate != nil {
				if name, known := candidate.manager(); known {
					manager = name
					break
				}
			}
			if owner == "." {
				break
			}
			owner = path.Dir(owner)
		}
		if manager == "" {
			seen["Check package manager"] = true
			continue
		}
		if manager == "yarn" {
			seen["Yarn"] = true
		} else if manager == "bun" {
			seen["Bun"] = true
		} else {
			seen[manager] = true
		}
		if owner == dir {
			switch manager {
			case "npm":
				if m.files["package-lock.json"] || m.files["npm-shrinkwrap.json"] {
					add("Dependencies", true, manager, "ci")
				}
			case "pnpm":
				if m.files["pnpm-lock.yaml"] {
					add("Dependencies", true, manager, "install", "--frozen-lockfile")
				}
			case "yarn":
				if m.files["yarn.lock"] {
					flag := "--immutable"
					if strings.HasPrefix(m.node.PackageManager, "yarn@1.") || m.node.PackageManager == "" {
						flag = "--frozen-lockfile"
					}
					add("Dependencies", true, manager, "install", flag)
				}
			case "bun":
				if m.files["bun.lock"] || m.files["bun.lockb"] {
					add("Dependencies", true, manager, "install", "--frozen-lockfile")
				}
			}
		}
		var names []string
		for name, body := range m.node.Scripts {
			if scriptName.MatchString(name) && strings.TrimSpace(body) != "" {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		for _, name := range names {
			required := slices.Contains([]string{"check", "lint", "typecheck", "type-check", "check:types", "build", "test", "test:unit", "format:check", "check:format"}, name)
			add(name, required, manager, "run", name)
		}
	}
	// Prefer explicit workspace wrappers over a duplicate child invocation.
	covered := map[string]bool{}
	for dir, m := range mods {
		if m.node == nil {
			continue
		}
		for name, body := range m.node.Scripts {
			if !scriptName.MatchString(name) {
				continue
			}
			parts := strings.Fields(body)
			if len(parts) == 5 && parts[0] == "npm" && parts[1] == "run" && parts[3] == "--workspace" && validDirectory(parts[4]) && parts[4] != "." {
				covered[path.Join(dir, parts[4])+"/"+parts[2]] = true
			}
		}
	}
	p.Suggested = slices.DeleteFunc(p.Suggested, func(step CheckStep) bool {
		m := mods[step.Directory]
		if m.node == nil || len(step.Args) != 2 || step.Args[0] != "run" {
			return false
		}
		return covered[step.Directory+"/"+step.Name] || m.files["go.mod"] && strings.TrimSpace(m.node.Scripts[step.Name]) == "go test ./..."
	})
	rank := func(s CheckStep) int {
		switch s.Name {
		case "Dependencies":
			return 0
		case "build":
			return 1
		}
		return 2
	}
	slices.SortStableFunc(p.Suggested, func(a, b CheckStep) int { return rank(a) - rank(b) })
	for tool := range seen {
		p.Tools = append(p.Tools, tool)
	}
	slices.Sort(p.Tools)
	p.Fingerprint = digest(encoded(inputs))
	if !validSteps(p.Suggested) {
		return p, profileLimit
	}
	return p, nil
}
