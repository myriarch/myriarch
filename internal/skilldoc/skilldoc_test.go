// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

// Package skilldoc checks the agent skill in plugins/myriarch/skills/myriarch against what it describes: the REST contract,
// the documentation pages, the GitOps validation of the server and the labels of the web UI. It has no code besides this test.
package skilldoc

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/apidoc"
	"github.com/myriarch/myriarch/internal/authz"
	"github.com/myriarch/myriarch/internal/blueprint"
	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/gitops"
)

const (
	root      = "../.."
	skillDir  = root + "/plugins/myriarch/skills/myriarch"
	template  = root + "/gitops-template/config"
	maxSkill  = 230 // lines of SKILL.md: it routes, the guides hold the steps
	maxGuide  = 120 // lines of one file in references/
	siteDocs  = "https://myriarch.dev/docs/"
	siteProj  = "https://myriarch.dev/project/"
	apiPrefix = "/api/v1"
)

// unlinked lists the pages below docs/getting-started, docs/tasks and docs/operations that the skill does not link, each
// with the reason. Every other page of these directories needs its place in SKILL.md or a guide.
var unlinked = map[string]string{
	"docs/operations/upgrade-to-v0-2-0.md":   "only for v0.1.0; https://myriarch.dev/docs/operations/upgrade/#from-v010 links it",
	"docs/tasks/run-two-replicas-locally.md": "a development setup: two replicas in development mode on one machine",
}

// numeric lists the placeholders of en.json that stand for a number.
var numeric = map[string]bool{"count": true, "n": true}

var (
	apiRef    = regexp.MustCompile(`(?:\b(GET|POST|PUT|PATCH|DELETE) +)?(?:https?://[^\s/]+|localhost:[0-9]+)?/api/v1(/[^\s` + "`" + `'"?)#]*)`)
	urlRef    = regexp.MustCompile(`https://myriarch\.dev/(?:docs|project)/[^\s)>\]|#` + "`" + `'"]*(?:#[^\s)>\]|` + "`" + `'"]*)?`)
	urlPath   = regexp.MustCompile(`^[a-z0-9/._-]*$`)
	paramSeg  = regexp.MustCompile(`^(?:\{[^}]*\}|<[^>]*>|\$[A-Za-z_]+)$`)
	fence     = regexp.MustCompile("^( *)(```+|~~~+)\\s*([A-Za-z0-9_-]*)")
	codeSpan  = regexp.MustCompile("`[^`\n]*`")
	jsonSpan  = regexp.MustCompile("`(\\{[^`\n]*\\})`")
	itemStart = regexp.MustCompile(`(?m)^[ \t]*(?:\n|[-*+] |[0-9]+\. |\|)`)
	italic    = regexp.MustCompile(`(?:^|[^\w*])\*([^\s*](?:[^*\n]*[^\s*])?)\*(?:[^\w*]|$)`)
	moustache = regexp.MustCompile(`\{\{([^}]*)\}\}`)
)

// skill returns SKILL.md and the files in references/ by their path below the skill directory. A Markdown file anywhere else
// fails the test: every check would skip it.
func skill(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(skillDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".md" {
			return err
		}
		rel, _ := filepath.Rel(skillDir, p)
		rel = filepath.ToSlash(rel)
		if dir, name := path.Split(rel); rel != "SKILL.md" && dir != "references/" {
			t.Errorf("%s: a guide belongs directly in references/ (checks and links read only SKILL.md and references/*.md), not %s", rel, name)
			return nil
		}
		b, err := os.ReadFile(p)
		files[rel] = string(b)
		return err
	}))
	return files
}

func lineOf(text string, i int) int { return strings.Count(text[:i], "\n") + 1 }

// block is a fenced code block: its info string, its body without the indentation of the fence, and the line of the fence.
type block struct {
	lang, body string
	line       int
}

// blocks returns the fenced code blocks of a Markdown text and the text with every block blanked out.
func blocks(text string) (out []block, prose string) {
	lines := strings.Split(text, "\n")
	open, indent, lang, start, body := "", 0, "", 0, []string(nil)
	for i, l := range lines {
		if m := fence.FindStringSubmatch(l); m != nil && (open == "" || strings.HasPrefix(m[2], open) && m[3] == "") {
			if open == "" {
				open, indent, lang, start, body = m[2], len(m[1]), m[3], i+1, nil
			} else {
				out = append(out, block{lang, strings.Join(body, "\n"), start})
				open = ""
			}
			lines[i] = ""
			continue
		}
		if open != "" {
			body = append(body, strings.TrimPrefix(l, strings.Repeat(" ", min(indent, len(l)-len(strings.TrimLeft(l, " "))))))
			lines[i] = ""
		}
	}
	return out, strings.Join(lines, "\n")
}

// contract loads the REST contract.
func contract(t *testing.T) *apidoc.Spec {
	t.Helper()
	raw, err := os.ReadFile(root + "/api/openapi.yaml")
	require.NoError(t, err)
	spec, err := apidoc.Load(raw)
	require.NoError(t, err)
	require.Equal(t, apiPrefix, spec.Servers[0].URL)
	return spec
}

// TestSkillAPICalls: every /api/v1 path of the skill, with its method when one precedes it, is an operation of api/openapi.yaml.
func TestSkillAPICalls(t *testing.T) {
	spec := contract(t)
	for name, text := range skill(t) {
		for _, m := range apiRef.FindAllStringSubmatchIndex(text, -1) {
			method, path := "", strings.TrimRight(text[m[4]:m[5]], ".,:;")
			if m[2] >= 0 {
				method = text[m[2]:m[3]]
			}
			if operation(spec, method, path) == nil {
				t.Errorf("%s:%d: %s %s%s is not an operation of api/openapi.yaml", name, lineOf(text, m[0]), method, apiPrefix, path)
			}
		}
	}
}

// operation matches a path of the skill against the contract: a {x}, <x> or $X of the skill matches any segment, a literal
// segment matches the same segment of the contract, and a path without a method may end before the end of an operation path
// ("under .../actions/"). Only when no operation matches that way, a literal may stand for a {param} of the contract, and
// not where another operation has that literal as a fixed segment under the same prefix (/fleets/match is not /fleets/{name}).
func operation(spec *apidoc.Spec, method, path string) *apidoc.Operation {
	want := strings.Split(strings.TrimSuffix(path, "/"), "/")
	for _, value := range []bool{false, true} {
		for _, op := range spec.Operations {
			got := strings.Split(op.Path, "/")
			if method != "" && (op.Method != method || len(got) != len(want)) || len(want) > len(got) {
				continue
			}
			ok := true
			for i, w := range want {
				ok = ok && (w == got[i] || paramSeg.MatchString(w) || value && strings.HasPrefix(got[i], "{") && !fixedSegment(spec, got[:i], w))
			}
			if ok {
				return op
			}
		}
	}
	return nil
}

// fixedSegment reports whether an operation of the contract has lit as a fixed segment after prefix, or further on
// when a {param} stands in between: .../fleets/actions is not a call with the parameter left out, because .../fleets/{name}/actions
// has "actions" as a fixed segment.
func fixedSegment(spec *apidoc.Spec, prefix []string, lit string) bool {
	for _, op := range spec.Operations {
		got := strings.Split(op.Path, "/")
		if len(got) <= len(prefix) || !slices.Equal(got[:len(prefix)], prefix) {
			continue
		}
		if got[len(prefix)] == lit || strings.HasPrefix(got[len(prefix)], "{") && slices.Contains(got[len(prefix)+1:], lit) {
			return true
		}
	}
	return false
}

// TestSkillCoversActions: every operation that needs the operator or admin role is named with its method and its path, so that
// a new action of the API gets its place in the skill in the pull request that adds it. A {param} of the contract may be
// written as <id> or as a value; the other segments are spelled out, so .../actions/<action> names no action.
func TestSkillCoversActions(t *testing.T) {
	spec := contract(t)
	files := skill(t)
	for _, op := range spec.Operations {
		p := authz.Permission(op.Permission)
		if !authz.RoleHas(domain.RoleAdmin, p) || authz.RoleHas(domain.RoleViewer, p) {
			continue // public, custom (machines and webhooks) or open to every viewer
		}
		segs := strings.Split(op.Path, "/")
		for i, s := range segs {
			if strings.HasPrefix(s, "{") {
				segs[i] = `[^/\s]+`
			} else {
				segs[i] = regexp.QuoteMeta(s)
			}
		}
		call := regexp.MustCompile(`\b` + op.Method + ` +\S*` + apiPrefix + strings.Join(segs, "/") + `(?:[^\w/-]|$)`)
		named := false
		for _, text := range files {
			named = named || call.MatchString(text)
		}
		if !named {
			t.Errorf("the skill does not name %s %s%s (%s): give it a place in SKILL.md or a guide", op.Method, apiPrefix, op.Path, op.Permission)
		}
	}
}

// TestSkillRequestBodies: a JSON object in a code span is the request body of the last POST, PUT or PATCH call before it in
// the same paragraph, list item or table row: each field is in the request schema of that operation (the server refuses
// unknown fields), and no required field is missing. Answers are not written as JSON objects after such a call.
func TestSkillRequestBodies(t *testing.T) {
	spec := contract(t)
	for name, text := range skill(t) {
		_, prose := blocks(text)
		for _, m := range jsonSpan.FindAllStringSubmatchIndex(prose, -1) {
			var body map[string]any
			if json.Unmarshal([]byte(prose[m[2]:m[3]]), &body) != nil {
				continue // not JSON, such as {"wave": <index>}
			}
			start := 0
			for _, b := range itemStart.FindAllStringIndex(prose[:m[0]], -1) {
				start = b[0]
			}
			calls := apiRef.FindAllStringSubmatch(prose[start:m[0]], -1)
			if len(calls) == 0 {
				continue
			}
			method, path := calls[len(calls)-1][1], strings.TrimRight(calls[len(calls)-1][2], ".,:;")
			op := operation(spec, method, path)
			if (method != "POST" && method != "PUT" && method != "PATCH") || op == nil {
				continue // an answer of a GET, or a path that TestSkillAPICalls reports
			}
			where := name + ":" + strconv.Itoa(lineOf(prose, m[0])) + ": the body of " + method + " " + apiPrefix + path
			schema := requestSchema(spec, op)
			if schema == nil {
				t.Errorf("%s: the operation takes no request body", where)
				continue
			}
			for field := range body {
				if _, ok := schema.Properties.Get(field); !ok {
					t.Errorf("%s: %q is not a field of the request schema", where, field)
				}
			}
			for _, field := range schema.Required {
				if _, ok := body[field]; !ok {
					t.Errorf("%s: the required field %q is missing", where, field)
				}
			}
		}
	}
}

// requestSchema returns the JSON schema of the request body of an operation, with a reference resolved (nil without a body).
func requestSchema(spec *apidoc.Spec, op *apidoc.Operation) *apidoc.Schema {
	if op.RequestBody == nil {
		return nil
	}
	mt, ok := op.RequestBody.Content.Get("application/json")
	if !ok || mt.Schema == nil {
		return nil
	}
	if ref := strings.TrimPrefix(mt.Schema.Ref, "#/components/schemas/"); ref != "" {
		schema, _ := spec.Schemas.Get(ref)
		return schema
	}
	return mt.Schema
}

// TestSkillLinks: every link to myriarch.dev/docs or /project names a page of the repository and an anchor of that page, every
// page below docs/getting-started, docs/tasks and docs/operations is linked or listed in unlinked, and SKILL.md links every
// file in references/.
func TestSkillLinks(t *testing.T) {
	linked := map[string]bool{}
	files := skill(t)
	for name, text := range files {
		for _, m := range urlRef.FindAllStringIndex(text, -1) {
			page, err := resolveURL(t, strings.TrimRight(text[m[0]:m[1]], ".,:;"))
			if err != nil {
				t.Errorf("%s:%d: %v", name, lineOf(text, m[0]), err)
				continue
			}
			linked[page] = true
		}
	}
	for _, dir := range []string{"getting-started", "tasks", "operations"} {
		pages, err := filepath.Glob(filepath.Join(root, "docs", dir, "*.md"))
		require.NoError(t, err)
		for _, p := range pages {
			rel := "docs/" + dir + "/" + filepath.Base(p)
			if filepath.Base(p) != "_index.md" && !linked[rel] && unlinked[rel] == "" {
				t.Errorf("%s is not linked from the skill: give it a place in SKILL.md or a guide", rel)
			}
		}
	}
	for rel := range unlinked {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("%s is listed in unlinked but does not exist: remove the entry", rel)
		}
	}
	for name := range files {
		if name != "SKILL.md" && !strings.Contains(files["SKILL.md"], "("+name+")") {
			t.Errorf("SKILL.md does not link %s", name)
		}
	}
}

// resolveURL checks a link to the website and returns the page of the repository that it names: the whole path is made of the
// characters that a page path has, the page exists, and the anchor, when there is one, is a heading of that page.
func resolveURL(t *testing.T, raw string) (string, error) {
	t.Helper()
	u, anchor, _ := strings.Cut(raw, "#")
	rest := strings.TrimPrefix(strings.TrimPrefix(u, siteDocs), siteProj)
	if !urlPath.MatchString(rest) {
		return "", fmt.Errorf("%s: the path has a character outside a-z, 0-9 and /._-", raw)
	}
	page := page(u)
	if page == "" {
		return "", fmt.Errorf("%s is no page of docs/ or website/content/project/", u)
	}
	if anchor != "" && !anchors(t, page)[anchor] {
		return "", fmt.Errorf("%s has no heading with the anchor #%s", page, anchor)
	}
	return page, nil
}

// page maps a URL of the website to the Markdown file it is built from ("" when there is none).
func page(u string) string {
	p, base := strings.TrimSuffix(strings.TrimPrefix(u, siteDocs), "/"), "docs"
	if strings.HasPrefix(u, siteProj) {
		p, base = strings.TrimSuffix(strings.TrimPrefix(u, siteProj), "/"), "website/content/project"
	}
	for _, c := range []string{base + "/" + p + ".md", base + "/" + p + "/_index.md"} {
		if st, err := os.Stat(filepath.Join(root, c)); err == nil && !st.IsDir() {
			return filepath.ToSlash(filepath.Clean(c))
		}
	}
	return ""
}

// TestSkillGitOpsBlocks: every YAML block with apiVersion: myriarch.dev/... passes the validation of myriarchd and myrctl
// (errors and warnings, as with --strict) inside gitops-template/config, where it replaces the objects of the same kind and
// name, so that its references to blueprints, policies and executors resolve. Every issue counts, also one that the block
// causes in another file (a blueprint that lacks a parameter): the template alone has none.
func TestSkillGitOpsBlocks(t *testing.T) {
	for name, text := range skill(t) {
		bs, _ := blocks(text)
		for _, b := range bs {
			if (b.lang != "yaml" && b.lang != "yml") || !strings.Contains(b.body, "apiVersion: myriarch.dev/") {
				continue
			}
			for _, is := range blockIssues(t, b.body) {
				t.Errorf("%s:%d: %s %s: %s (%s:%d)", name, b.line, is.Severity, is.Code, is.Message, is.File, is.Line)
			}
		}
	}
}

// blockIssues validates the template with the objects of a YAML block in place of the objects of the same kind and name.
func blockIssues(t *testing.T, body string) domain.Issues {
	t.Helper()
	base, _ := gitops.Parse(os.DirFS(template), ".", "template")
	inTemplate := objects(base)
	repo := fstest.MapFS{"skill.yaml": {Data: []byte(body)}}
	own, _ := gitops.Parse(repo, ".", "skill")
	replaced := map[string]bool{}
	for key := range objects(own) {
		replaced[inTemplate[key]] = true
	}
	require.NoError(t, fs.WalkDir(os.DirFS(template), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || replaced[p] {
			return err
		}
		data, err := os.ReadFile(filepath.Join(template, p))
		repo[p] = &fstest.MapFile{Data: data}
		return err
	}))
	return gitops.Validate(repo, ".", "skill", blueprint.NewRenderer(blueprint.Options{}), nil).Issues
}

// TestSkillGitOpsBlocksSeeded: a block that the template fleet cannot render, and a fleet of the template, are told apart.
func TestSkillGitOpsBlocksSeeded(t *testing.T) {
	fleet, err := os.ReadFile(filepath.Join(template, "fleets", "linux-hosts.yaml"))
	require.NoError(t, err)
	require.Empty(t, blockIssues(t, string(fleet)))
	wrong := strings.Replace(string(fleet), "  parameters:\n    gatewayEndpoint: gateway.example.com:4317\n", "", 1)
	require.NotEqual(t, string(fleet), wrong)
	require.NotEmpty(t, blockIssues(t, wrong), "a fleet without a required parameter of its blueprint")
}

// objects maps "Kind/name" to the file of every object of a snapshot.
func objects(s *domain.GitOpsSnapshot) map[string]string {
	m := map[string]string{}
	if s == nil {
		return m
	}
	for _, o := range s.Fleets {
		m["Fleet/"+o.Name] = o.Source.Path
	}
	for _, o := range s.Blueprints {
		m["Blueprint/"+o.Name] = o.Source.Path
	}
	for _, o := range s.RolloutPolicies {
		m["RolloutPolicy/"+o.Name] = o.Source.Path
	}
	for _, o := range s.Executors {
		m["Executor/"+o.Name] = o.Source.Path
	}
	for _, o := range s.Inventories {
		m["Inventory/"+o.Name] = o.Source.Path
	}
	return m
}

// TestSkillUILabels: text in single asterisks is a label of the web UI (web/src/i18n/en.json). A label with {{x}} is compared
// literally; a label with the value filled in matches the label with a number in place of {{count}} or {{n}}. Other
// placeholders have no pattern: write such a label in full as en.json has it, or add the placeholder to numeric.
func TestSkillUILabels(t *testing.T) {
	raw, err := os.ReadFile(root + "/web/src/i18n/en.json")
	require.NoError(t, err)
	var tree any
	require.NoError(t, json.Unmarshal(raw, &tree))
	labels, patterns := map[string]bool{}, []*regexp.Regexp(nil)
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, c := range v {
				walk(c)
			}
		case string:
			labels[v] = true
			if strings.Contains(v, "{{") {
				numbers := true
				pat := moustache.ReplaceAllStringFunc(v, func(ph string) string {
					numbers = numbers && numeric[moustache.FindStringSubmatch(ph)[1]]
					return "\x00"
				})
				parts := strings.Split(pat, "\x00")
				for i := range parts {
					parts[i] = regexp.QuoteMeta(parts[i])
				}
				if numbers {
					patterns = append(patterns, regexp.MustCompile("^"+strings.Join(parts, "[0-9]+")+"$"))
				}
			}
		}
	}
	walk(tree)
	for name, text := range skill(t) {
		_, prose := blocks(text)
		prose = codeSpan.ReplaceAllStringFunc(prose, func(s string) string { return strings.Repeat(" ", len(s)) })
		prose = strings.ReplaceAll(prose, "**", "  ")
		for _, m := range italic.FindAllStringSubmatchIndex(prose, -1) {
			label := prose[m[2]:m[3]]
			ok := labels[label]
			for _, p := range patterns {
				ok = ok || !strings.Contains(label, "{{") && p.MatchString(label)
			}
			if !ok {
				t.Errorf("%s:%d: *%s* is not a label of web/src/i18n/en.json (italics are for UI labels only)", name, lineOf(prose, m[2]), label)
			}
		}
	}
}

// TestSkillSize keeps the skill small: SKILL.md routes, a guide holds the steps of one task and links the pages for the rest.
func TestSkillSize(t *testing.T) {
	for name, text := range skill(t) {
		limit := maxGuide
		if name == "SKILL.md" {
			limit = maxSkill
		}
		if n := strings.Count(text, "\n"); n > limit {
			t.Errorf("%s has %d lines, more than %d: link the documentation instead of copying it", name, n, limit)
		}
	}
}

// TestOperationMatching: the paths of the table are matched against the contract with a seeded wrong path in each group.
func TestOperationMatching(t *testing.T) {
	spec := contract(t)
	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"POST", "/fleets/<fleet>/actions/select-version", true},
		{"POST", "/fleets/linux-hosts/actions/select-version", true},
		{"POST", "/fleets/{name}/actions/clear-version-selection", true},
		{"GET", "/rollouts/<id>/targets", true},
		{"", "/fleets/<fleet>/actions/", true},
		{"", "/fleets/match", true},
		{"POST", "/releases/actions/refresh", true},
		// a parameter left out where its literal is a fixed segment of a deeper operation
		{"POST", "/fleets/actions/select-version", false},
		{"", "/fleets/actions", false},
		{"", "/fleets/actions/select-version", false},
		{"", "/rollouts/targets", false},
		{"", "/agents/actions/restart", false},
		{"", "/fleets/select-version", false},
		{"", "/agents/restart", false},
		{"", "/rollouts/approve", false},
		// a path that is no operation, and a wrong method
		{"GET", "/fleets/<fleet>/actions/select-version", false},
		{"POST", "/fleets/<fleet>/actions/no-such-action", false},
		{"", "/no-such-collection", false},
	} {
		require.Equal(t, c.ok, operation(spec, c.method, c.path) != nil, "%s %s", c.method, c.path)
	}
}

// TestResolveURL: a link names the whole path, a page and an anchor of that page; the seeded wrong links fail.
func TestResolveURL(t *testing.T) {
	good := siteDocs + "operations/troubleshooting/"
	for _, u := range []string{good, good + "#rollouts", siteDocs + "tasks/roll-out-a-collector-version/#policies-on-the-host"} {
		_, err := resolveURL(t, u)
		require.NoError(t, err, u)
	}
	for _, c := range []struct{ name, url string }{
		{"uppercase in the path", siteDocs + "operations/Troubleshooting/"},
		{"a character outside the set", siteDocs + "operations/trouble~shooting/"},
		{"an escape", siteDocs + "operations/trouble%20shooting/"},
		{"an asterisk", siteDocs + "operations/troubleshooting*/"},
		{"a missing page", siteDocs + "operations/no-such-page/"},
		{"a missing anchor", good + "#no-such-heading"},
		{"an anchor with uppercase", good + "#Rollouts"},
		{"a missing project page", siteProj + "no-such-page/"},
	} {
		_, err := resolveURL(t, c.url)
		require.Error(t, err, c.name)
	}
}
