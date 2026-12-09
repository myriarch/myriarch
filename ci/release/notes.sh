#!/usr/bin/env bash
# Copyright The Myriarch Authors
# SPDX-License-Identifier: Apache-2.0

# Renders the release notes of a tag from deploy/release/notes.md.tmpl and CHANGELOG.md (job `draft` of the release workflow,
# ADR-0035). Privileged job: it runs with a PATH without go, node, pnpm, make and goreleaser.
#
#   ci/release/notes.sh --tag TAG --commit SHA --signer FILE --out FILE [--template FILE] [--changelog FILE]
#
# Environment: WINDOWS_SIGNING (off|signpath|kms), WINDOWS_UNSIGNED_FINAL_TAG (empty or one final tag), IMAGE_TAGS (comma separated:
# X.Y.Z-rc.N for an rc tag, X.Y.Z,X.Y for a final tag, as meta.sh computes them), SERVER_INDEX_DIGEST, UPDATER_INDEX_DIGEST.
# --signer is the signer.json of the Windows signing hook (deploy/release/README.md). The defaults of the other options are
# deploy/release/notes.md.tmpl and CHANGELOG.md of this checkout.
#
# Rendering (python3 -I)
#   1. The header of the template (its leading "#" lines and blank lines) is dropped. "##" headings are kept.
#   2. Blocks "<!-- if NAME -->" ... "<!-- end NAME -->" (each on its own line, no nesting, all closed) are kept or removed. NAME is
#      rc (rc tag), final (final tag), unsigned (WINDOWS_SIGNING=off), unsigned-exception (final tag with off) or signed (any other
#      mode). The signer file has to agree with the mode: off needs signed false and provider off; another mode needs signed
#      true, provider equal to the mode and a subject [signer_mismatch]; the exception needs WINDOWS_UNSIGNED_FINAL_TAG equal to the
#      tag [exception_mismatch].
#   3. {{NAME}} placeholders are replaced; an unknown one, an unknown block name or a broken block is [template_invalid], and
#      anything of the template syntax left in the text before the changelog is inserted is [template_leftover].
#   4. CHANGELOG_SECTION: for an rc tag the body of "## Unreleased" (or "## [Unreleased]"), for a final tag the body of
#      "## [X.Y.Z] - YYYY-MM-DD", up to the next "## " heading, without the heading. Fenced code blocks keep their text but hide
#      headings; HTML comments are removed. An empty section is [changelog_missing]. A section of more than 60,000 characters is
#      replaced by its subsections "Upgrade notes", "Deprecated", "Removed" and "Security", unchanged and in the order of the
#      changelog, plus one sentence that links CHANGELOG.md at the tag for the rest. If none of them exists, or they with the
#      sentence are longer than 60,000 characters as well, one line that links CHANGELOG.md at the tag is used instead. Then the
#      relative links of the text (paths from the repository root, as in CHANGELOG.md) become links to the files of the tag, https://github.com/<repository>/blob/<tag>/<path> (tree for a
#      directory, raw for an image; the anchor is kept), because the release page does not resolve relative links. Links with a
#      scheme, #anchors and text in fenced code blocks and code spans stay. A link to a path that the commit HEAD does not have, one
#      that leaves the repository or starts with / is [changelog_link].
#   5. The text is at most 100,000 characters [notes_too_long], contains no SPDX line, and ends with exactly one newline.
#
# Exit status: 0 ok, 1 refused, 2 usage error.
set -euo pipefail
# shellcheck source=ci/release/common.sh
. "$(dirname "${BASH_SOURCE[0]}")/common.sh"

USAGE="notes.sh --tag TAG --commit SHA --signer FILE --out FILE [--template FILE] [--changelog FILE]"
tag="" commit="" signer="" out="" template="${ROOT}/deploy/release/notes.md.tmpl" changelog="${ROOT}/CHANGELOG.md"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --tag) need_value "$1" "$#"; tag="$2"; shift 2 ;;
    --commit) need_value "$1" "$#"; commit="$2"; shift 2 ;;
    --signer) need_value "$1" "$#"; signer="$2"; shift 2 ;;
    --out) need_value "$1" "$#"; out="$2"; shift 2 ;;
    --template) need_value "$1" "$#"; template="$2"; shift 2 ;;
    --changelog) need_value "$1" "$#"; changelog="$2"; shift 2 ;;
    -h|--help) sed -n '2,/^set -euo pipefail$/p' "${BASH_SOURCE[0]}" | sed -e '/^set -euo/d' -e 's/^# \{0,1\}//'; exit 0 ;;
    *) usage_err "${USAGE}" ;;
  esac
done
[ -n "${tag}" ] && [ -n "${commit}" ] && [ -n "${signer}" ] && [ -n "${out}" ] || usage_err "${USAGE}"
load_identity
check_match tag_invalid "--tag" "${tag}" "${TAG_RE}"
check_match commit_invalid "--commit" "${commit}" "${COMMIT_RE}"
for v in "${signer}" "${out}" "${template}" "${changelog}"; do check_text file_missing "a path argument" "${v}"; done
[ -f "${signer}" ] || err file_missing "the signer file ${signer} does not exist"
[ -f "${template}" ] || err file_missing "the template ${template} does not exist"
[ -f "${changelog}" ] || err file_missing "${changelog} does not exist"
[ ! -e "${out}" ] || err out_exists "${out} exists already"

mode="${WINDOWS_SIGNING:-}"
exception="${WINDOWS_UNSIGNED_FINAL_TAG:-}"
image_tags="${IMAGE_TAGS:-}"
server_digest="${SERVER_INDEX_DIGEST:-}"
updater_digest="${UPDATER_INDEX_DIGEST:-}"
check_text signer_mismatch "WINDOWS_SIGNING" "${mode}"
case "${mode}" in off|signpath|kms) ;; *) err signer_mismatch "WINDOWS_SIGNING is not off, signpath or kms" ;; esac
check_text exception_mismatch "WINDOWS_UNSIGNED_FINAL_TAG" "${exception}"
check_match image_tags_invalid "IMAGE_TAGS" "${image_tags}" '^[0-9A-Za-z.,-]+$'
check_match image_digest_invalid "SERVER_INDEX_DIGEST" "${server_digest}" "${DIGEST_RE}"
check_match image_digest_invalid "UPDATER_INDEX_DIGEST" "${updater_digest}" "${DIGEST_RE}"

version="${tag#v}"
base="${version%%-*}"
kind=final
want_tags="${base},${base%.*}"
case "${version}" in *-rc.*) kind=rc; want_tags="${version}" ;; esac
[ "${image_tags}" = "${want_tags}" ] || err image_tags_invalid "IMAGE_TAGS '${image_tags}' is not '${want_tags}', the tags of ${tag}"

# the tags as Markdown: `0.1.0` and `0.1`
tags_md=""
old_ifs="${IFS}"
IFS=,
for t in ${image_tags}; do
  if [ -z "${tags_md}" ]; then tags_md="\`${t}\`"; else tags_md="${tags_md} and \`${t}\`"; fi
done
IFS="${old_ifs}"

python3 -I - "${template}" "${changelog}" "${signer}" "${out}" "${tag}" "${kind}" "${mode}" "${exception}" \
  "TAG=${tag}" "VERSION=${version}" "BASE_VERSION=${base}" "COMMIT=${commit}" "REPOSITORY=${RELEASE_REPOSITORY}" \
  "IDENTITY=$(identity_exact "${tag}")" "IDENTITY_REGEXP=$(identity_pattern)" "IDENTITY_BOUND_REGEXP=$(identity_bound "${version}")" \
  "OIDC_ISSUER=${RELEASE_OIDC_ISSUER}" "SIGNER_WORKFLOW=$(signer_workflow "${tag}")" \
  "SERVER_IMAGE=${RELEASE_IMAGE_SERVER}" "UPDATER_IMAGE=${RELEASE_IMAGE_UPDATER}" "SERVER_DIGEST=${server_digest}" "UPDATER_DIGEST=${updater_digest}" \
  "IMAGE_TAGS=${tags_md}" "PROVENANCE_ASSET=myriarch_${version}_provenance.intoto.jsonl" \
  "UPDATER_ASSET_LINUX_AMD64=myriarch-updater_${version}_linux_amd64" \
  "CHANGELOG_URL=https://github.com/${RELEASE_REPOSITORY}/blob/${tag}/CHANGELOG.md" "REPO_ROOT=${ROOT}" <<'PY'
import datetime, json, posixpath, re, subprocess, sys
from urllib.parse import quote, unquote, urlsplit

(template_path, changelog_path, signer_path, out_path, tag, kind, mode, exception) = sys.argv[1:9]
values = {}
for arg in sys.argv[9:]:
    name, _, value = arg.partition("=")
    values[name] = value
SCRIPT = "notes"
SECTION_LIMIT = 60000
NOTES_LIMIT = 100000


def fail(code, msg):
    print("[%s] ERROR [%s] %s" % (SCRIPT, code, msg), file=sys.stderr)
    sys.exit(1)


# ---- the signer file against the mode -----------------------------------------------------------------------------------------
try:
    signer = json.load(open(signer_path, encoding="utf-8"))
    assert isinstance(signer, dict)
except (OSError, ValueError, AssertionError):
    fail("signer_mismatch", "the signer file is not a JSON object")
if mode == "off":
    if signer.get("signed") is not False or signer.get("provider") != "off":
        fail("signer_mismatch", "WINDOWS_SIGNING is off but the signer file does not say signed false and provider off")
else:
    subject = signer.get("subject")
    if signer.get("signed") is not True or signer.get("provider") != mode or not isinstance(subject, str) or not subject.strip():
        fail("signer_mismatch", "WINDOWS_SIGNING is %s but the signer file does not say signed true, provider %s and a subject" % (mode, mode))
    if len(subject) > 300 or re.search(r"[\x00-\x1f\x7f`]|\{\{|<!--", subject):
        fail("signer_mismatch", "the signer subject has characters that cannot go into the notes")
    values["WINDOWS_SIGNER_SUBJECT"] = subject
    values["WINDOWS_SIGNER_PROVIDER"] = mode
if kind == "final" and mode == "off" and exception != tag:
    fail("exception_mismatch", "a final tag with unsigned Windows files needs WINDOWS_UNSIGNED_FINAL_TAG equal to %s" % tag)

active = {
    "rc": kind == "rc",
    "final": kind == "final",
    "unsigned": mode == "off",
    "unsigned-exception": kind == "final" and mode == "off",
    "signed": mode != "off",
}

# ---- the template ---------------------------------------------------------------------------------------------------------------
lines = open(template_path, encoding="utf-8").read().split("\n")
while lines and (lines[0].strip() == "" or lines[0] == "#" or lines[0].startswith("# ")):
    lines.pop(0)
body, block = [], None
RESTRICTED = ("WINDOWS_SIGNER_SUBJECT", "WINDOWS_SIGNER_PROVIDER")
KNOWN = set(values) | set(RESTRICTED) | {"CHANGELOG_SECTION"}
for line in lines:
    m = re.match(r"^<!-- (if|end) ([A-Za-z0-9-]+) -->\s*$", line)
    if m:
        op, name = m.groups()
        if name not in active:
            fail("template_invalid", "unknown block name '%s'" % name)
        if op == "if":
            if block is not None:
                fail("template_invalid", "block '%s' starts inside block '%s' (blocks do not nest)" % (name, block))
            block = name
        else:
            if block != name:
                fail("template_invalid", "'end %s' does not close the open block" % name)
            block = None
        continue
    for p in re.findall(r"\{\{([A-Za-z0-9_]*)\}\}", line):
        if p not in KNOWN:
            fail("template_invalid", "unknown placeholder {{%s}}" % p)
        if p in RESTRICTED and block != "signed":
            fail("template_invalid", "{{%s}} is only allowed inside the 'signed' block" % p)
    if block is None or active[block]:
        body.append(line)
if block is not None:
    fail("template_invalid", "block '%s' is not closed" % block)

# one blank line at most between the parts of the template, no blank lines at its ends
text, blank = [], False
for line in body:
    if line.strip() == "":
        if blank or not text:
            continue
        blank = True
    else:
        blank = False
    text.append(line)
while text and text[-1].strip() == "":
    text.pop()
text = "\n".join(text)

SENTINEL = "\x00CHANGELOG\x00"
text = text.replace("{{CHANGELOG_SECTION}}", SENTINEL)
text = re.sub(r"\{\{([A-Za-z0-9_]+)\}\}", lambda m: values[m.group(1)], text)
if "{{" in text or "}}" in text or "<!-- if" in text or "<!-- end" in text:
    fail("template_leftover", "the rendered text still has template syntax")


# ---- the changelog section --------------------------------------------------------------------------------------------------------
def sections(path):
    """[(heading, [lines])] of the '## ' sections. A '## ' line in a fenced code block or an HTML comment is no heading; fenced text
    stays verbatim, HTML comments are removed."""
    out, fence, comment = [], None, False
    for raw in open(path, encoding="utf-8").read().split("\n"):
        line = raw.rstrip("\r")
        if fence is None and not comment:
            m = re.match(r"^ {0,3}(`{3,}|~{3,})", line)
            if m:
                fence = m.group(1)[0] * 3
                if out:
                    out[-1][1].append(line)
                continue
        elif fence is not None:
            if re.match(r"^ {0,3}" + re.escape(fence[0]) + r"{3,}\s*$", line):
                fence = None
            if out:
                out[-1][1].append(line)
            continue
        kept, rest = "", line
        while rest:
            if comment:
                end = rest.find("-->")
                if end < 0:
                    rest = ""
                else:
                    comment = False
                    rest = rest[end + 3:]
            else:
                start = rest.find("<!--")
                if start < 0:
                    kept += rest
                    rest = ""
                else:
                    kept += rest[:start]
                    comment = True
                    rest = rest[start + 4:]
        if kept == "" and line != "":
            continue
        if kept.startswith("## "):
            out.append((kept, []))
        elif out:
            if kept.strip() == "" and out[-1][1] and out[-1][1][-1].strip() == "":
                continue  # a removed comment leaves two blank lines: keep one
            out[-1][1].append(kept)
    return out


KEEP_SUBSECTIONS = ("Upgrade notes", "Deprecated", "Removed", "Security")


def subsections(lines):
    """[(name, [lines])] of the '### ' subsections of a section (the lines of sections() above, comments already removed). A '### '
    line in a fenced code block is no heading. The lines keep their heading."""
    out, fence = [], None
    for line in lines:
        if fence is None:
            m = re.match(r"^ {0,3}(`{3,}|~{3,})", line)
            if m:
                fence = m.group(1)[0] * 3
            elif line.startswith("### "):
                out.append((line[4:].strip(), [line]))
                continue
        elif re.match(r"^ {0,3}" + re.escape(fence[0]) + r"{3,}\s*$", line):
            fence = None
        if out:
            out[-1][1].append(line)
    return out



# ---- absolute links in the changelog text -----------------------------------------------------------------------------------------
def absolute_links(section):
    """The relative link targets of the final changelog text (the paths are relative to the repository root, where CHANGELOG.md sits)
    become https://github.com/<REPOSITORY>/{blob,tree}/<tag>/<path>, with the anchor and the query kept, because the release page
    does not resolve relative links. Links with a scheme, #anchors and text in fenced code blocks and code spans stay. The targets
    are read from `git ls-tree` of HEAD; a link to a path that HEAD does not have, one that leaves the repository or starts with /
    stops the job [changelog_link]."""
    if "\0" in section:
        fail("changelog_link", "the changelog section contains a NUL character")
    out = list(section)

    def blank(a, b):
        for i in range(a, b):
            if out[i] != "\n":
                out[i] = "\0"

    pos, fence, start = 0, None, 0
    for line in section.splitlines(True):
        body = line.rstrip("\r\n")
        if fence is None:
            m = re.match(r"^ {0,3}(`{3,}|~{3,})(.*)$", body)
            if m and not (m.group(1)[0] == "`" and "`" in m.group(2)):
                fence, start = m.group(1), pos
        else:
            m = re.match(r"^ {0,3}(" + re.escape(fence[0]) + "{" + str(len(fence)) + r",})[ \t]*$", body)
            if m:
                blank(start, pos + len(body))
                fence = None
        pos += len(line)
    if fence is not None:
        blank(start, len(section))
    # a code span may continue over a line ending inside a paragraph, but not over a blank or masked line or into a list item,
    # heading or table row
    stop = r"\n[ \t>]*(?:\n|\0|[-*+][ \t]|\d{1,9}[.)][ \t]|#{1,6}[ \t]|\|)"
    for m in re.finditer(r"(?<!`)(`+)(?!`)(?:(?!" + stop + r").)+?(?<!`)\1(?!`)", "".join(out), re.S):
        blank(m.start(), m.end())
    masked = "".join(out)
    scheme = re.compile(r"^[A-Za-z][A-Za-z0-9+.-]*:")
    inline = re.compile(
        r"(?P<img>!?)\[(?:[^\[\]]|\[[^\[\]]*\])*\]\([ \t\r\n]*(?P<target><[^<>\r\n]*>|[^\s()<>]+)"
        r"""(?:[ \t\r\n]+(?:"[^"]*"|'[^']*'|\([^()]*\)))?[ \t\r\n]*\)"""
    )
    refdef = re.compile(r"(?m)^ {0,3}\[[^\]\r\n]+\]:[ \t]*(?:\r?\n[ \t]*)?(?P<target><[^<>\r\n]*>|\S+)")
    types = None
    edits = []
    for rx in (inline, refdef):
        for m in rx.finditer(masked):
            t, a, b = m.group("target"), m.start("target"), m.end("target")
            angle = t.startswith("<") and t.endswith(">")
            if angle:
                t = t[1:-1]
            if scheme.match(t) or t.startswith("#"):
                continue
            where = "line %d of the changelog section: " % (section.count("\n", 0, a) + 1)
            if t == "" or t.startswith("/"):
                fail("changelog_link", where + "the link '%s' is empty, site-absolute or protocol-relative; write it relative to the repository root" % t)
            sp = urlsplit(t)
            rel = posixpath.normpath(unquote(sp.path))
            if rel == ".." or rel.startswith("../"):
                fail("changelog_link", where + "the link %s leaves the repository" % t)
            if types is None:
                try:
                    raw = subprocess.run(["git", "-C", values["REPO_ROOT"], "ls-tree", "-r", "-t", "-z", "--full-tree", "HEAD"],
                                         check=True, capture_output=True).stdout
                except (OSError, subprocess.CalledProcessError) as e:
                    fail("changelog_link", "git ls-tree HEAD failed: %s" % type(e).__name__)
                types = {".": "tree"}
                for rec in raw.split(b"\0"):
                    meta, _, p = rec.partition(b"\t")
                    if p:
                        types[p.decode("utf-8")] = meta.split()[1].decode("ascii")
            kind = types.get(rel)
            if kind not in ("blob", "tree"):
                fail("changelog_link", where + "the link %s names %s, which is not a file or directory of the commit HEAD" % (t, rel))
            url = "https://github.com/%s/%s/%s%s" % (values["REPOSITORY"], "raw" if m.groupdict().get("img") else kind, tag,
                                                      "" if rel == "." else "/" + quote(rel, safe="/"))
            if sp.query:
                url += "?" + sp.query
            if sp.fragment:
                url += "#" + sp.fragment
            edits.append((a, b, "<" + url + ">" if angle else url))
    for a, b, url in sorted(edits, reverse=True):
        section = section[:a] + url + section[b:]
    return section


version = tag[1:]
if kind == "rc":
    pick = [b for h, b in sections(changelog_path) if re.match(r"^## \[?Unreleased\]?\s*$", h)]
else:
    pat = re.compile(r"^## \[" + re.escape(version) + r"\] - (\d{4}-\d{2}-\d{2})\s*$")
    pick = []
    for h, b in sections(changelog_path):
        m = pat.match(h)
        if m:
            try:
                datetime.date.fromisoformat(m.group(1))
            except ValueError:
                continue
            pick.append(b)
if not pick:
    fail("changelog_missing", "CHANGELOG.md has no section for %s" % ("Unreleased" if kind == "rc" else version))
body = list(pick[0])
while body and body[0].strip() == "":
    body.pop(0)
while body and body[-1].strip() == "":
    body.pop()
section = "\n".join(body)
if not section.strip():
    fail("changelog_missing", "the CHANGELOG.md section for %s is empty" % ("Unreleased" if kind == "rc" else version))
if len(section) > SECTION_LIMIT:
    full = len(section)
    kept = []
    for name, sub in subsections(body):
        if name in KEEP_SUBSECTIONS:
            while sub and sub[-1].strip() == "":
                sub.pop()
            kept.append("\n".join(sub))
    rest = "The other changes of this release are listed in [CHANGELOG.md](%s)." % values["CHANGELOG_URL"]
    if kept and len("\n\n".join(kept + [rest])) <= SECTION_LIMIT:
        section = "\n\n".join(kept + [rest])
        print("[%s] the changelog section has %d characters; the notes keep its Upgrade notes, Deprecated, Removed and Security and link to CHANGELOG.md for the rest" % (SCRIPT, full), file=sys.stderr)
    else:
        section = "The changes of this release are listed in [CHANGELOG.md](%s)." % values["CHANGELOG_URL"]
        print("[%s] the changelog section has %d characters; the notes link to CHANGELOG.md instead" % (SCRIPT, full), file=sys.stderr)
section = absolute_links(section)
text = text.replace(SENTINEL, section)

text = text.rstrip("\n") + "\n"
if len(text) > NOTES_LIMIT:
    fail("notes_too_long", "the notes have %d characters, the limit is %d" % (len(text), NOTES_LIMIT))
if "SPDX-License-Identifier" in text:
    fail("template_leftover", "the notes contain an SPDX line (the header of the template must be dropped)")
with open(out_path, "x", encoding="utf-8") as f:
    f.write(text)
print("[%s] wrote %s (%d characters)" % (SCRIPT, out_path, len(text)), file=sys.stderr)
PY
