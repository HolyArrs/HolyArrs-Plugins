"""Warns when HolyArrs has a permission .github/scopes.json lacks. Never fails the check.

    python .github/scripts/scopes_drift.py path/to/plugin_scopes.json
"""
import json
import pathlib
import sys

app = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
listed = json.loads((pathlib.Path(__file__).resolve().parents[1] / "scopes.json").read_text(encoding="utf-8"))["scopes"]
missing = sorted((set(app["routes"].values()) | set(app["new"])) - set(listed))
if missing:
    print(f"::warning::.github/scopes.json lacks permissions HolyArrs has: {', '.join(missing)}")
