"""Publisher-only compilation. No source patches or Go tools on the site."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--sdk", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    out = args.out.resolve()
    out.mkdir(exist_ok=True, parents=True)
    overlay = Path(__file__).resolve().parent / "overlay"
    env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH="amd64", GOWORK="off")
    with tempfile.TemporaryDirectory() as work:
        staging = Path(work)
        for directory in ("internal", "cmd", "web"):
            shutil.copytree(args.sdk / directory, staging / directory)
        for name in ("go.mod", "go.sum"):
            shutil.copyfile(args.sdk / name, staging / name)
        shutil.copytree(overlay, staging, dirs_exist_ok=True)
        # Run the reviewed SQL and policy checks from the engine, too.
        # A standalone plugins checkout can be paired with a separate styles tree.
        source = overlay.parent.parent
        catalog = staging / "catalog"
        catalog.mkdir()
        shutil.copytree(source / "plugins", catalog / "plugins")
        styles = source / "styles"
        if not styles.is_dir():
            styles = source.parent / "broka-styles" / "styles"
        if styles.is_dir():
            shutil.copytree(styles, catalog / "styles")
        else:
            (catalog / "styles").mkdir()
        subprocess.run(["go", "run", "-mod=readonly", "./cmd/broka-sign",
                        "-mode", "check", "-packages", str(catalog)],
                       cwd=work, env=env, check=True)
        for product, command in (("forum", "broka"), ("blog", "blog")):
            subprocess.run(["go", "vet", "-mod=readonly", "./cmd/" + command],
                           cwd=work, env=env, check=True)
            subprocess.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                            "-ldflags=-s -w", "-o", str(out / (product + "-engine")),
                            "./cmd/" + command], cwd=work, env=env, check=True)

if __name__ == "__main__":
    main()
