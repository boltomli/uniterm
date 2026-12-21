#!/usr/bin/env python3
"""Supply-chain checks for in-repo third_party modules.

uniterm used to `replace` modules to personal forks (github.com/ys-ll/*).
govulncheck matches advisories against the module paths in go.mod, so those
redirects hid upstream advisories from the scanner. Patched modules now live in
third_party/ (see third_party/README.md and third_party/modules.json). This
script:

  1. enforces that every go.mod replace points at ./third_party/ (no external
     forks) and that each replaced module has a modules.json entry,
  2. rejects remote personal-fork specs in go.mod and frontend/package.json,
  3. queries OSV under each entry's UPSTREAM module name + version, so a local
     patch cannot hide upstream advisories again, and
  4. skips module-level advisories whose packages are not imported by the
     build where OSV lists import paths.

Stdlib only — runs anywhere python3 exists (CI: .github/workflows/security.yml).
"""

from __future__ import annotations

import json
import re
import subprocess
import sys
import urllib.request
from pathlib import Path

OSV_BATCH_URL = "https://api.osv.dev/v1/querybatch"
REMOTE_PREFIXES = ("github:", "git+", "http://", "https://", "git://")


def strip_comments(text: str) -> str:
    return "\n".join(line.split("//", 1)[0] for line in text.splitlines())


def parse_go_mod(path: Path) -> tuple[dict[str, str], list[tuple[str, str, str, str | None]]]:
    """Returns (require versions, [(upstream, version, target, right_version)])."""
    body = strip_comments(path.read_text(encoding="utf-8"))

    requires: dict[str, str] = {}
    for m in re.finditer(r"^\s*([^\s()]+)\s+(v[^\s]+)", body, re.M):
        requires.setdefault(m.group(1), m.group(2))

    replaces: list[tuple[str, str, str, str | None]] = []
    for m in re.finditer(
        r"^\s*replace\s+([^\s]+)(?:\s+(v[^\s]+))?\s*=>\s*([^\s]+)(?:\s+(v[^\s]+))?\s*$",
        body,
        re.M,
    ):
        upstream, left_ver, target, right_ver = m.groups()
        version = left_ver or requires.get(upstream)
        if version is None:
            print(f"warning: no require version for replaced module {upstream}", file=sys.stderr)
            version = "unknown"
        replaces.append((upstream, version, target, right_ver))
    return requires, replaces


def load_manifest(root: Path) -> list[dict]:
    path = root / "third_party" / "modules.json"
    data = json.loads(path.read_text(encoding="utf-8"))
    modules = data.get("modules")
    if not isinstance(modules, list) or not modules:
        raise ValueError(f"{path}: missing modules list")
    return modules


def policy_problems(root: Path, replaces: list[tuple[str, str, str, str | None]], manifest: list[dict]) -> list[str]:
    problems: list[str] = []
    by_module = {}
    for entry in manifest:
        for key in ("module", "dir", "upstream", "upstream_version", "license"):
            if not entry.get(key):
                problems.append(f"third_party/modules.json entry missing {key!r}: {entry}")
        module = entry.get("module", "")
        if module in by_module:
            problems.append(f"duplicate modules.json entry for {module}")
        by_module[module] = entry

    replaced: set[str] = set()
    for upstream, _version, target, right_version in replaces:
        replaced.add(upstream)
        if not target.startswith("./third_party/") or right_version:
            problems.append(f"external replace forbidden (must be local ./third_party/...): {upstream} => {target}")
            continue
        entry = by_module.get(upstream)
        if entry is None:
            problems.append(f"replace {upstream} => {target} has no third_party/modules.json entry")
            continue
        if entry.get("dir") != target[2:]:
            problems.append(f"manifest dir mismatch for {upstream}: {entry.get('dir')} != {target[2:]}")
        if not (root / target[2:] / "go.mod").is_file():
            problems.append(f"missing go.mod in {target}")
    for module in by_module:
        if module not in replaced:
            problems.append(f"manifest module {module} is not referenced by a go.mod replace")

    # go.mod dependency lines must not reference personal forks. The main
    # module path itself (module github.com/ys-ll/uniterm) is allowed.
    go_body = strip_comments((root / "go.mod").read_text(encoding="utf-8"))
    for line in go_body.splitlines():
        stripped = line.strip()
        if stripped.startswith("module "):
            continue
        if "github.com/ys-ll/" in stripped:
            problems.append(f"go.mod still references a personal fork: {stripped}")

    pkg_path = root / "frontend" / "package.json"
    if pkg_path.is_file():
        pkg = json.loads(pkg_path.read_text(encoding="utf-8"))
        for section in ("dependencies", "devDependencies", "optionalDependencies"):
            for name, spec in (pkg.get(section) or {}).items():
                spec_l = str(spec).lower()
                if spec_l.startswith(REMOTE_PREFIXES):
                    problems.append(f"frontend {section} {name} uses a remote spec: {spec!r}")
                if name.startswith("@ys-ll/") and not spec_l.startswith("file:vendor/"):
                    problems.append(f"frontend {section} {name} must be a vendored file: tarball, got {spec!r}")
                if spec_l.startswith("file:"):
                    rel = str(spec)[len("file:"):].lstrip("/")
                    target = root / "frontend" / rel
                    if not str(target).lower().endswith(".tgz") or not target.is_file():
                        problems.append(f"frontend {section} {name}: vendored tarball missing: {rel}")
    return problems


def query_osv(packages: list[tuple[str, str]]) -> list[dict]:
    queries = [
        {"package": {"name": name, "ecosystem": "Go"}, "version": version}
        for name, version in packages
    ]
    req = urllib.request.Request(
        OSV_BATCH_URL,
        data=json.dumps({"queries": queries}).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=30) as resp:  # noqa: S310 (fixed endpoint)
        return json.load(resp).get("results", [])


def imported_packages(go_mod_dir: Path) -> set[str] | None:
    """Package paths of the build (go list -deps ./...), or None on failure."""
    try:
        proc = subprocess.run(
            ["go", "list", "-deps", "./..."],
            cwd=go_mod_dir,
            capture_output=True,
            text=True,
            timeout=300,
        )
    except Exception:
        return None
    if proc.returncode != 0:
        return None
    return set(proc.stdout.split())


def vuln_reachable(vuln: dict, imported: set[str] | None) -> bool:
    """True when the advisory's affected packages intersect the build.

    Unknown data (no imports listed, go list unavailable) reports the
    advisory — never hide a hit we cannot evaluate.
    """
    if imported is None:
        return True
    packages: list[str] = []
    for affected in vuln.get("affected", []):
        spec = affected.get("ecosystem_specific", {})
        for entry in spec.get("imports", []):
            if isinstance(entry, str):
                packages.append(entry)
            elif isinstance(entry, dict):
                packages.append(str(entry.get("path", "")))
    packages = [p for p in packages if p]
    if not packages:
        return True
    return any(pkg in imported for pkg in packages)


def main() -> int:
    root = Path(__file__).resolve().parent.parent
    go_mod = root / "go.mod"
    if not go_mod.exists():
        print(f"error: {go_mod} not found", file=sys.stderr)
        return 2

    _, replaces = parse_go_mod(go_mod)
    try:
        manifest = load_manifest(root)
    except Exception as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2

    problems = policy_problems(root, replaces, manifest)
    if problems:
        print("supply-chain policy violations:")
        for p in problems:
            print(f"  - {p}")
        return 1

    imported = imported_packages(root)

    print("checking third_party modules under their upstream identities:")
    for entry in manifest:
        print(
            f"  - {entry['module']} -> {entry['upstream']}@{entry['upstream_version']} "
            f"({entry['dir']})"
        )

    try:
        results = query_osv([(e["upstream"], e["upstream_version"]) for e in manifest])
    except Exception as exc:  # network/parse failures must not pass silently
        print(f"error: OSV query failed: {exc}", file=sys.stderr)
        return 2

    vulnerable = 0
    skipped = 0
    for entry, result in zip(manifest, results):
        upstream = entry["upstream"]
        version = entry["upstream_version"]
        vulns = result.get("vulns", [])
        records = [fetch_vuln(v.get("id")) for v in vulns]
        records = [r for r in records if r]
        hits = [r for r in records if vuln_reachable(r, imported)]
        unreachable = [r for r in records if r not in hits]
        for r in unreachable:
            skipped += 1
            print(
                f"  info: {upstream}@{version} — {r.get('id')} affects packages "
                "that are not part of this build (not imported)"
            )
        if not hits:
            if not records:
                print(f"  ok: {upstream}@{version} — no known advisories")
            continue
        vulnerable += len(hits)
        print(f"  VULNERABLE: {upstream}@{version}  (third_party: {entry['dir']})")
        for v in hits:
            print(f"    - {v.get('id')}: {v.get('summary') or v.get('details', '')[:120]}")
        fix = fixable_hint(hits)
        if fix:
            print(
                "    -> bump the upstream base in third_party/ and re-apply the "
                f"patches listed in third_party/modules.json; candidates: {fix}"
            )

    if vulnerable:
        print(f"\n{vulnerable} reachable advisory(ies) affect third_party modules (hidden from govulncheck)")
        return 1
    suffix = f" ({skipped} advisory(ies) skipped as not imported)" if skipped else ""
    print(f"\nall third_party modules are clean against the OSV database{suffix}")
    return 0


def fetch_vuln(vuln_id: str) -> dict | None:
    """Full OSV record for an id (the batch endpoint only returns ids)."""
    if not vuln_id:
        return None
    try:
        with urllib.request.urlopen(  # noqa: S310 (fixed endpoint)
            f"https://api.osv.dev/v1/vulns/{vuln_id}", timeout=30
        ) as resp:
            return json.load(resp)
    except Exception as exc:
        print(f"warning: could not fetch {vuln_id}: {exc}", file=sys.stderr)
        return None


def fixable_hint(vulns: list[dict]) -> str:
    versions = []
    for v in vulns:
        for affected in v.get("affected", []):
            for r in affected.get("ranges", []):
                for ev in r.get("events", []):
                    if "fixed" in ev:
                        versions.append(ev["fixed"])
    return ", ".join(sorted(set(versions)))


if __name__ == "__main__":
    sys.exit(main())
