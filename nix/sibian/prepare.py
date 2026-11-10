"""Bring a node's hub-data in line with the federation repository.

    python3 prepare.py <config.json> <hub-data>

Runs before serve.py starts (ExecStartPre of sibian.service). The operator
files serve.py reads are declared in cclan.toml and cities/*.toml, so this
writes them from config.json and removes the ones the spec no longer sets.
Records, sites, files, keys of cities and the log's leaves are never
touched: they belong to the people who signed them.

The one file it never overwrites is tlog/log.json. Its origin and keys are
fixed the first time serve.py runs; the copy from clan vars is only placed
when there is none yet (a fresh node, or a node whose data was imported
keeps the log it already has).
"""

import json
import os
import shutil
import sys

MANAGED_LISTS = {
    # file in hub-data: key in config.json
    "base.txt": "base",
    "founders.txt": "founders",
    "reserved.txt": "reserved",
    "blocked.txt": "blocked",
    "ai.txt": "ai",
    "stt.txt": "stt",
}


def write(path, data, mode=0o644):
    """Write data to path only when it changes, atomically."""
    try:
        with open(path, "rb") as f:
            if f.read() == data:
                os.chmod(path, mode)
                return False
    except OSError:
        pass
    tmp = path + ".cclan"
    with open(tmp, "wb") as f:
        f.write(data)
    os.chmod(tmp, mode)
    os.replace(tmp, path)
    return True


def drop(path):
    try:
        os.remove(path)
        return True
    except FileNotFoundError:
        return False


def lines(items):
    return "".join(f"{x}\n" for x in items).encode()


def main():
    conf_path, keep = sys.argv[1], sys.argv[2]
    with open(conf_path, encoding="utf-8") as f:
        conf = json.load(f)
    os.makedirs(os.path.join(keep, "tlog"), exist_ok=True)
    changed = []

    log = os.path.join(keep, "tlog", "log.json")
    if not os.path.exists(log) and conf.get("logKey"):
        shutil.copyfile(conf["logKey"], log)
        os.chmod(log, 0o600)
        changed.append("tlog/log.json (from clan vars)")

    for name, key in MANAGED_LISTS.items():
        path = os.path.join(keep, name)
        items = conf.get(key) or []
        if items:
            if write(path, lines(items)):
                changed.append(name)
        elif drop(path):
            changed.append(name + " (removed)")

    for name, key in (("home.txt", "home"), ("pages.txt", "pages")):
        path = os.path.join(keep, name)
        if conf.get(key):
            if write(path, (conf[key] + "\n").encode()):
                changed.append(name)
        elif drop(path):
            changed.append(name + " (removed)")

    witnesses = conf.get("witnesses") or []
    path = os.path.join(keep, "tlog", "witnesses.json")
    if witnesses:
        body = json.dumps({"quorum": conf.get("quorum", 0), "witnesses": witnesses}, indent=1, sort_keys=True) + "\n"
        if write(path, body.encode()):
            changed.append("tlog/witnesses.json")
    elif drop(path):
        changed.append("tlog/witnesses.json (removed)")

    watch = conf.get("watch") or []
    path = os.path.join(keep, "tlog", "watch.json")
    if watch:
        if write(path, (json.dumps(watch, indent=1, sort_keys=True) + "\n").encode()):
            changed.append("tlog/watch.json")
    elif drop(path):
        changed.append("tlog/watch.json (removed)")

    # Server-wide API keys, from clan vars; cities bring their own instead.
    keys = conf.get("keys") or {}
    for name in ("deepseek.key", "openrouter.key", "soniox.key"):
        path = os.path.join(keep, name)
        if name in keys:
            with open(keys[name], "rb") as f:
                if write(path, f.read().strip() + b"\n", 0o600):
                    changed.append(name)
        elif drop(path):
            changed.append(name + " (removed)")

    # What this node is, for people who ssh in (and `cclan status`).
    write(os.path.join(keep, "cclan.json"), (json.dumps(conf.get("about", {}), indent=1, sort_keys=True) + "\n").encode())
    for c in changed:
        print(f"cclan: {c}")


if __name__ == "__main__":
    main()
