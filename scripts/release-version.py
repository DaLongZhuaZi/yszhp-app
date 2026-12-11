"""Validate the stable tag, version and release notes before packaging."""
import re
import sys
from pathlib import Path

tag = sys.argv[1]
match = re.fullmatch(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", tag)
if not match:
    sys.exit("A stable release tag must look like v0.0.13.")
version = tag[1:]
major, minor, patch = map(int, match.groups())
if minor > 99 or patch > 99:
    sys.exit("Minor and patch must each fit inside the Android version code.")
version_code = major * 10000 + minor * 100 + patch
source = Path("mygo.config.ts").read_text(encoding="utf-8")
if re.findall(r'^\s*version:\s*"([^"]+)"\s*,', source, re.M) != [version]:
    sys.exit("Release tag and mygo.config.ts version differ.")
if re.findall(r"^\s*versionCode:\s*(\d+)\s*,", source, re.M) != [str(version_code)]:
    sys.exit("Android versionCode does not match the release.")
notes = Path("docs/releases") / f"{version}.md"
if not notes.is_file() or not notes.read_text(encoding="utf-8").strip():
    sys.exit(f"Release notes missing: {notes}")
print(f"version={version}")
print(f"version_code={version_code}")
print(f"notes={notes.as_posix()}")
