// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package skilldoc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/authz"
	"github.com/myriarch/myriarch/internal/brand"
	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/updater"
)

// factsAllow lists names that the skill uses and that the references below do not have, each with the reason. A name belongs here
// only when it is right and the reference cannot show it; a name that is wrong is fixed in the skill. An entry that no longer
// matches anything is an error. The list is empty on purpose.
var factsAllow = map[string]string{}

// roleFacts gives, for every permission of internal/authz, the words with which the roles table of SKILL.md names it in the row of
// the lowest role that has it. A new permission without an entry fails the test: the skill needs its line in the same pull request.
var roleFacts = map[authz.Permission]string{
	authz.PermRead:                "read everything",
	authz.PermSavedFilters:        "save filters",
	authz.PermAgentsOperate:       "restart, resync",
	authz.PermAgentsDelete:        "forget agents",
	authz.PermRolloutsOperate:     "rollout actions",
	authz.PermFleetVersionSet:     "choose or clear a version",
	authz.PermReleasesAcknowledge: "acknowledge releases",
	authz.PermGitOpsSync:          "sync gitops",
	authz.PermArtifactsManage:     "prefetch and delete artifacts",
	authz.PermNotificationsTest:   "test notifications",
	authz.PermAuditRead:           "read the audit log",
	authz.PermTokensManage:        "api tokens",
	authz.PermEnrollmentManage:    "enrollment tokens",
	authz.PermUsersManage:         "users and roles",
}

var (
	binaryRef = regexp.MustCompile(`(?:^|[\s(/=` + "`" + `])(` + regexp.QuoteMeta(brand.ServerBinary) + `|` + regexp.QuoteMeta(brand.CLIBinary) + `|` +
		regexp.QuoteMeta(brand.UpdaterBinary) + `|` + regexp.QuoteMeta(brand.SimBinary) + `)(?:\.exe)?(?:\s+(.*))?$`)
	chainSplit  = regexp.MustCompile(`\s*(?:&&|\|\||;|\|)\s*`)
	flagLine    = regexp.MustCompile(`^\s*(?:-([A-Za-z0-9]),\s+)?--([A-Za-z0-9][A-Za-z0-9-]*)`)
	wordArg     = regexp.MustCompile(`^[a-z][a-z-]*$`)
	dottedKey   = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*(?:\[[0-9]*\])?(?:\.(?:[A-Za-z][A-Za-z0-9]*(?:\[[0-9]*\])?|\*|<[a-z-]+>|\[[0-9]+\]))+`)
	settingRow  = regexp.MustCompile("^\\| `([A-Za-z0-9.\\[\\]<>-]+)` \\|")
	indexSeg    = regexp.MustCompile(`\[[0-9]*\]`)
	nameSeg     = regexp.MustCompile(`<[a-z-]+>`)
	sectionHead = regexp.MustCompile(`^## ([a-z]+)$`)
	setFlag     = regexp.MustCompile(`--set(?:-string|-json|-literal)?[ =](\S+)`)
	setKey      = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.\[\]-]*)=`)
	roleRow     = regexp.MustCompile("^\\| `([a-z_]+)` \\| (.*) \\|$")
)

// factSource is the reference that the facts check compares the skill with.
type factSource struct {
	commands map[string]map[string]bool // "myrctl validate" -> its flags, "--strict" and "-o" alike
	settings map[string]bool            // keys of the server configuration, with [] and <name> as the reference writes them
	updater  map[string]bool            // keys of updater.yaml
	sections map[string]bool            // top-level keys of the server configuration
	chart    map[string]any             // values.schema.json
}

func loadFactSource(t *testing.T) *factSource {
	t.Helper()
	f := &factSource{commands: map[string]map[string]bool{}, settings: map[string]bool{}, updater: updaterKeys(reflect.TypeOf(updater.Config{}), ""), sections: map[string]bool{}}

	files, err := filepath.Glob(filepath.Join(root, "docs", "reference", "cli", "*.md"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, p := range files {
		name := strings.TrimSuffix(filepath.Base(p), ".md")
		if name == "_index" {
			continue
		}
		flags := map[string]bool{"--help": true, "-h": true}
		b, err := os.ReadFile(p)
		require.NoError(t, err)
		for _, l := range strings.Split(string(b), "\n") {
			if m := flagLine.FindStringSubmatch(l); m != nil {
				flags["--"+m[2]] = true
				if m[1] != "" {
					flags["-"+m[1]] = true
				}
			}
		}
		f.commands[strings.ReplaceAll(name, "_", " ")] = flags
	}

	b, err := os.ReadFile(filepath.Join(root, "docs", "reference", "configuration.md"))
	require.NoError(t, err)
	for _, l := range strings.Split(string(b), "\n") {
		if m := sectionHead.FindStringSubmatch(l); m != nil {
			f.sections[m[1]] = true
		}
		if m := settingRow.FindStringSubmatch(l); m != nil {
			f.settings[normKey(m[1])] = true
		}
	}
	require.NotEmpty(t, f.settings)

	b, err = os.ReadFile(filepath.Join(root, "deploy", "helm", "myriarch", "values.schema.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, &f.chart))
	return f
}

// updaterKeys lists the dotted yaml keys of the updater configuration.
func updaterKeys(t reflect.Type, prefix string) map[string]bool {
	keys := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if name == "" || name == "-" {
			continue
		}
		keys[prefix+name] = true
		if t.Field(i).Type.Kind() == reflect.Struct && t.Field(i).Type.NumField() > 0 && t.Field(i).Type.PkgPath() != "time" {
			for k := range updaterKeys(t.Field(i).Type, prefix+name+".") {
				keys[k] = true
			}
		}
	}
	return keys
}

// normKey writes an index as [] and a placeholder as <name>, as the configuration reference does.
func normKey(k string) string {
	return nameSeg.ReplaceAllString(indexSeg.ReplaceAllString(k, "[]"), "<name>")
}

// resourceAttributes are names of OpenTelemetry resource attributes that look like a chart value or a setting.
var resourceAttributes = map[string]bool{"service.name": true, "service.instance.id": true, "service.version": true, "service.namespace": true}

// snippet is a piece of the skill that holds commands or names: a code span, or a line of a code block that is not YAML.
type snippet struct {
	line int
	text string
}

func snippets(text string) []snippet {
	var out []snippet
	bs, prose := blocks(text)
	for _, b := range bs {
		if b.lang == "yaml" || b.lang == "yml" || b.lang == "json" {
			continue
		}
		first, joined := 0, ""
		for i, l := range strings.Split(b.body, "\n") {
			l, _, _ = strings.Cut(l, " #") // a comment names no command
			if joined == "" {
				first = i
			}
			if trimmed := strings.TrimRight(l, " \t"); strings.HasSuffix(trimmed, "\\") {
				joined += strings.TrimSuffix(trimmed, "\\") + " " // a continuation line belongs to its command
				continue
			}
			out = append(out, snippet{b.line + 1 + first, joined + l})
			joined = ""
		}
		if joined != "" {
			out = append(out, snippet{b.line + 1 + first, joined})
		}
	}
	for _, m := range codeSpan.FindAllStringIndex(prose, -1) {
		out = append(out, snippet{lineOf(prose, m[0]), strings.Trim(prose[m[0]:m[1]], "`")})
	}
	return out
}

// check returns the mismatches of a skill file with the references; allowed collects the names of factsAllow that it needed.
func (f *factSource) check(name, text string, allowed map[string]bool) []string {
	var problems []string
	report := func(s snippet, key, format string, args ...any) {
		if factsAllow[key] != "" {
			allowed[key] = true
			return
		}
		problems = append(problems, fmt.Sprintf("%s:%d: %s", name, s.line, fmt.Sprintf(format, args...)))
	}
	for _, s := range snippets(text) {
		for _, part := range chainSplit.Split(s.text, -1) {
			for _, m := range binaryRef.FindAllStringSubmatch(part, -1) {
				problems = append(problems, f.checkCommand(name, s, m[1], m[2], report)...)
			}
		}
		for _, key := range dottedKey.FindAllString(s.text, -1) {
			problems = append(problems, f.checkKey(name, s, key, report)...)
		}
		for _, m := range setFlag.FindAllStringSubmatch(s.text, -1) {
			for _, pair := range strings.Split(m[1], ",") {
				if k := setKey.FindStringSubmatch(pair); k != nil && !f.chartHas(k[1]) {
					report(s, k[1], "%s of --set is not a value of deploy/helm/myriarch/values.schema.json", k[1])
				}
			}
		}
	}
	return problems
}

// checkCommand compares one invocation of a binary with the command reference: every word that names a subcommand and every flag.
func (f *factSource) checkCommand(_ string, s snippet, bin, rest string, report func(snippet, string, string, ...any)) []string {
	cmd, tokens := bin, strings.Fields(rest)
	for i, tok := range tokens {
		if tok == "|" || tok == "&&" || tok == "||" || tok == ";" || tok == "&" || tok == ">" || strings.HasPrefix(tok, "#") {
			tokens = tokens[:i]
			break
		}
	}
	i := 0
	for ; i < len(tokens) && !strings.HasPrefix(tokens[i], "-"); i++ {
		if _, ok := f.commands[cmd+" "+tokens[i]]; ok {
			cmd += " " + tokens[i]
			continue
		}
		hasChildren := slices.ContainsFunc(sortedKeys(f.commands), func(k string) bool { return strings.HasPrefix(k, cmd+" ") })
		if hasChildren && wordArg.MatchString(tokens[i]) && tokens[i] != "help" && tokens[i] != "completion" {
			report(s, cmd+" "+tokens[i], "%q is not a command of the reference docs/reference/cli (%s)", cmd+" "+tokens[i], cmd)
		}
		break
	}
	flags := f.commands[cmd]
	for _, tok := range tokens[i:] {
		flag, _, _ := strings.Cut(tok, "=")
		if len(flag) < 2 || flag[0] != '-' || strings.Trim(flag, "-") == "" || !isFlagWord(flag) {
			continue
		}
		if !flags[flag] {
			report(s, flag, "%s is not a flag of %q in docs/reference/cli", flag, cmd)
		}
	}
	return nil
}

func isFlagWord(s string) bool {
	return regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9-]*$`).MatchString(s)
}

// checkKey compares a dotted name with the server configuration (when its first part is a section of it) or with the chart values
// (when it is a top-level value of the chart), so that a setting is named with its full key. A name that is the tail of a full key
// (oidc.roleMapping for auth.oidc.roleMapping) is reported with the full key.
func (f *factSource) checkKey(_ string, s snippet, key string, report func(snippet, string, string, ...any)) []string {
	first, _, _ := strings.Cut(key, ".")
	first, _, _ = strings.Cut(first, "[")
	norm := normKey(key)
	switch {
	case resourceAttributes[key] || f.updater[norm]:
		// an attribute of the telemetry or a key of updater.yaml
	case f.sections[first]:
		k := strings.TrimSuffix(norm, ".*")
		if f.settingMatches(k, norm != k || strings.HasSuffix(k, "[]")) {
			return nil
		}
		if strings.HasSuffix(key, ".com") || strings.HasSuffix(key, ".test") || strings.HasSuffix(key, ".org") {
			return nil
		}
		report(s, key, "%s is not a setting in docs/reference/configuration.md (use the full key)", key)
	case f.chartTop(first):
		if !f.chartHas(key) {
			report(s, key, "%s is not a value of deploy/helm/myriarch/values.schema.json", key)
		}
	default:
		for _, x := range sortedKeys(f.settings) {
			if strings.HasSuffix(x, "."+norm) {
				report(s, key, "%s is the end of the setting %s in docs/reference/configuration.md: use the full key", key, x)
				break
			}
		}
	}
	return nil
}

// settingMatches reports whether a normalized key is a setting, or (with prefix) the start of one. A <name> of the reference
// stands for any name, and a written name matches it.
func (f *factSource) settingMatches(key string, prefix bool) bool {
	want := strings.Split(key, ".")
	for _, x := range sortedKeys(f.settings) {
		got := strings.Split(x, ".")
		if len(got) < len(want) || len(got) > len(want) && !prefix {
			continue
		}
		ok := true
		for i, w := range want {
			ok = ok && (w == got[i] || got[i] == "<name>" || w == "<name>")
		}
		if ok {
			return true
		}
	}
	return false
}

func (f *factSource) chartTop(name string) bool {
	props, _ := f.chart["properties"].(map[string]any)
	_, ok := props[name]
	return ok
}

// chartHas resolves a dotted path in the schema of the chart values: through properties, $ref, items and an
// additionalProperties schema; a free-form object accepts every name below it.
func (f *factSource) chartHas(path string) bool {
	node := any(f.chart)
	for _, seg := range strings.Split(path, ".") {
		if seg == "*" || strings.HasPrefix(seg, "[") {
			continue
		}
		seg, _, _ = strings.Cut(seg, "[")
		obj := f.deref(node)
		if obj == nil {
			return false
		}
		if items, ok := obj["items"]; ok && obj["properties"] == nil {
			obj = f.deref(items)
		}
		if !objectLike(obj) {
			return false // the path continues below a value
		}
		if props, ok := obj["properties"].(map[string]any); ok {
			if next, ok := props[seg]; ok {
				node = next
				continue
			}
		}
		switch ap := obj["additionalProperties"].(type) {
		case map[string]any:
			node = ap
			continue
		case bool:
			if ap {
				return true
			}
		default:
			if obj["properties"] == nil {
				return true // a free-form object
			}
		}
		return false
	}
	return true
}

// objectLike reports whether a schema node describes an object: it says so, or it names neither a type nor an enum.
func objectLike(obj map[string]any) bool {
	_, enum := obj["enum"]
	switch t := obj["type"].(type) {
	case nil:
		return !enum
	case string:
		return t == "object"
	case []any:
		return slices.Contains(t, any("object"))
	}
	return false
}

func (f *factSource) deref(node any) map[string]any {
	obj, _ := node.(map[string]any)
	for i := 0; obj != nil && i < 10; i++ {
		ref, _ := obj["$ref"].(string)
		if ref == "" {
			break
		}
		var cur any = f.chart
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			m, _ := cur.(map[string]any)
			cur = m[part]
		}
		obj, _ = cur.(map[string]any)
	}
	return obj
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// checkRoles compares the roles table of SKILL.md with internal/authz: the rows are the roles of the domain, and each permission is
// named (with the words of roleFacts) in the row of the lowest role that has it, and in no row of a lower role.
func checkRoles(text string) []string {
	var problems []string
	order := domain.Roles()
	rows := map[domain.Role]string{}
	for _, l := range strings.Split(text, "\n") {
		if m := roleRow.FindStringSubmatch(l); m != nil && m[1] != "Role" {
			rows[domain.Role(m[1])] = strings.ToLower(m[2])
		}
	}
	for _, r := range order {
		if rows[r] == "" {
			problems = append(problems, fmt.Sprintf("the roles table has no row for the role %q", r))
		}
	}
	for r := range rows {
		if !slices.Contains(order, r) {
			problems = append(problems, fmt.Sprintf("the roles table has a row for %q, which is no role of internal/domain", r))
		}
	}
	known := map[authz.Permission]bool{}
	for _, p := range authz.PermissionsFor(domain.RoleAdmin) {
		known[p] = true
		words, ok := roleFacts[p]
		if !ok {
			problems = append(problems, fmt.Sprintf("the permission %q has no entry in roleFacts: name it in the roles table of SKILL.md", p))
			continue
		}
		lowest := slices.IndexFunc(order, func(r domain.Role) bool { return authz.RoleHas(r, p) })
		for i, r := range order {
			has := strings.Contains(rows[r], words)
			switch {
			case i == lowest && !has:
				problems = append(problems, fmt.Sprintf("the row of %q does not say %q (permission %s)", r, words, p))
			case i != lowest && has:
				problems = append(problems, fmt.Sprintf("the row of %q says %q, but the lowest role with the permission %s is %q", r, words, p, order[lowest]))
			}
		}
	}
	for p := range roleFacts {
		if !known[p] {
			problems = append(problems, fmt.Sprintf("roleFacts names %q, which is no permission of internal/authz: remove the entry", p))
		}
	}
	return problems
}

// TestSkillFacts: the subcommands and flags that the skill names are in docs/reference/cli, the server settings are full keys of
// docs/reference/configuration.md, the chart values are in deploy/helm/myriarch/values.schema.json, and the roles table says what
// internal/authz grants. Run make docs-gen first when a reference is out of date.
func TestSkillFacts(t *testing.T) {
	f := loadFactSource(t)
	allowed := map[string]bool{}
	files := skill(t)
	for _, name := range sortedKeys(files) {
		for _, p := range f.check(name, files[name], allowed) {
			t.Error(p)
		}
	}
	for _, p := range checkRoles(files["SKILL.md"]) {
		t.Error("SKILL.md: " + p)
	}
	for name := range factsAllow {
		if !allowed[name] {
			t.Errorf("factsAllow lists %q, which the skill no longer needs: remove the entry", name)
		}
	}
}

// TestSkillFactsSeeded: a wrong name of each kind is reported, and the right one is not.
func TestSkillFactsSeeded(t *testing.T) {
	f := loadFactSource(t)
	check := func(text string) []string { return f.check("seed.md", text, map[string]bool{}) }
	for _, ok := range []string{
		"`myrctl validate --strict --components x.json config`", "`myrctl render --dir config --sample a -o json`", "`myriarchd version`",
		"`myriarchd config validate --config f.yaml`", "`myriarch-sim run --profile p.yaml --agents 50`", "`auth.oidc.roleMapping`",
		"`artifacts.*`", "`serviceMonitor.enabled`", "`tests.enabled`", "`helm upgrade --set tests.enabled=false`", "`gitops.auth.tokenFile`",
		"```bash\nbin/myriarchd dev --gitops-dir x --data-dir .dev &\n```",
		"`notifications.channels[].urlFile`", "`executors.secrets.<name>.env`", "`executors.secrets.vault.env`", "`service.name`", "`service.instance.id`",
		"`server.allowInsecureTransport`", "`myriarch-updater.exe status --config c.yaml`",
		"`helm upgrade --set tests.enabled=false,serviceMonitor.enabled=true`",
		"```bash\nmyrctl validate --strict \\\n  --components x.json config\n```",
	} {
		require.Empty(t, check(ok), ok)
	}
	for _, c := range []struct{ name, text string }{
		{"an unknown flag", "`myrctl validate --no-such-flag`"},
		{"an unknown flag in a block", "```bash\nmyrctl render --dir config --nosuch\n```"},
		{"a flag of another command", "`myrctl render --strict`"},
		{"an unknown subcommand", "`myriarchd frobnicate`"},
		{"an unknown short flag", "`myrctl validate -z`"},
		{"an unknown setting", "`auth.oidc.roleMappin`"},
		{"an unknown key below a setting", "`auth.oidc.roleMapping.nosuch`"},
		{"a setting without its section", "`oidc.roleMapping`"},
		{"a setting of another section named by its tail", "`auth.tokenFile`"},
		{"a list setting with a wrong name", "`notifications.channels[].urlFiel`"},
		{"a placeholder setting with a wrong name", "`executors.secrets.<name>.nosuch`"},
		{"an unknown flag after &&", "`myrctl validate --strict config && myrctl render --nosuch`"},
		{"an unknown flag after a pipe", "`myrctl validate config | myrctl render --nosuch`"},
		{"an unknown flag on a continuation line", "```bash\nmyrctl render \\\n  --dir config \\\n  --nosuch\n```"},
		{"an unknown flag of the Windows binary", "`myriarch-updater.exe status --nosuch`"},
		{"an unknown chart value in the second --set", "`helm upgrade --set tests.enabled=false,serviceMonitor.enabeld=true`"},
		{"a chart path below a boolean", "`tests.enabled.nosuch`"},
		{"a chart path below an enum", "`image.pullPolicy.x`"},
		{"an unknown chart value", "`serviceMonitor.enabeld`"},
		{"an unknown chart value of --set", "`helm upgrade --set tests.enabeld=false`"},
		{"a chart value below a closed object", "`tests.nosuch.deeper`"},
	} {
		require.NotEmpty(t, check(c.text), c.name)
	}

	table := "| Role | Can do |\n|---|---|\n| `viewer` | Read everything but users; save filters |\n" +
		"| `auditor` | Read the audit log |\n" +
		"| `fleet_operator` | Rollout actions; choose or clear a version; acknowledge releases; restart, resync agents |\n" +
		"| `operator` | Sync GitOps; prefetch and delete artifacts; test notifications; forget agents |\n" +
		"| `admin` | API tokens; enrollment tokens; users and roles |\n"
	require.Empty(t, checkRoles(table))
	for _, c := range []struct{ name, from, to string }{
		{"a permission in the row of a higher role", "save filters", "save filters; sync GitOps"},
		{"a permission that moved to a lower role", "API tokens; ", ""},
		{"a permission that the table lacks", "Read the audit log", "Nothing more"},
		{"a fleet_operator permission in the operator row", "rollout actions; ", ""},
		{"a role that does not exist", "| `admin` |", "| `owner` |"},
	} {
		wrong := strings.Replace(table, c.from, c.to, 1)
		switch c.name {
		case "a permission that moved to a lower role":
			wrong = strings.Replace(strings.Replace(table, c.from, c.to, 1), "test notifications", "test notifications; API tokens", 1)
		case "a fleet_operator permission in the operator row":
			wrong = strings.Replace(strings.Replace(table, c.from, c.to, 1), "forget agents", "forget agents; rollout actions", 1)
		}
		require.NotEqual(t, table, wrong, c.name)
		require.NotEmpty(t, checkRoles(wrong), c.name)
	}
}
