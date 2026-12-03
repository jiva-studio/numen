#!/usr/bin/env python3
"""Materializes tools/promo/project/numen_promo_full.openscreen with local absolute paths."""
import json
import pathlib
import sys


def main() -> None:
    proj_dir = pathlib.Path(__file__).resolve().parent
    src = proj_dir / "numen_promo_full.openscreen"
    dst = pathlib.Path(sys.argv[1]).expanduser().resolve() if len(sys.argv) > 1 else pathlib.Path.home() / "Desktop" / "numen_promo_full.openscreen"

    project = json.loads(src.read_text())
    for asset in project.get("assets", []):
        rel = asset.get("originalPath", "")
        if rel.startswith("assets/"):
            asset["originalPath"] = str((proj_dir / rel).resolve())

    dst.write_text(json.dumps(project, indent=2) + "\n")
    print(f"Prepared Openscreen project: {dst}")


if __name__ == "__main__":
    main()
