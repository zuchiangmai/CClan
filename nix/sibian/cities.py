"""sibian-cities: the cities founded on this node, as JSON lines.

    sibian-cities [hub-data]

A city is its founding record (polis/found) on the tag polis:<first 16 of
the city number>; the city number is the fingerprint of that record and the
founder is its author (server/city.py, learn). `cclan city found` runs this
over ssh to record the number of a city it placed here, which is what
home.txt needs. Only records whose signature verifies are listed.
"""

import json
import os
import sys
import urllib.parse

sys.path.insert(0, os.environ["SIBIAN_SERVER"])
from server.record import fingerprint, intact  # noqa: E402


def main():
    keep = sys.argv[1] if len(sys.argv) > 1 else "/var/lib/sibian/hub-data"
    for name in sorted(os.listdir(keep)):
        if not name.endswith(".jsonl"):
            continue
        tag = urllib.parse.unquote(name[:-6])
        if not tag.startswith("polis:"):
            continue
        with open(os.path.join(keep, name), "rb") as f:
            for line in f:
                try:
                    rec = json.loads(line)
                except ValueError:
                    continue
                e = rec.get("e") if isinstance(rec, dict) else None
                if not isinstance(e, dict) or e.get("type") != "polis/found" or not intact(rec):
                    continue
                body = e.get("body") if isinstance(e.get("body"), dict) else {}
                print(json.dumps({
                    "id": fingerprint(e),
                    "founder": e.get("by"),
                    "name": body.get("name", ""),
                    "at": e.get("at"),
                    "tag": tag,
                }, ensure_ascii=False))


if __name__ == "__main__":
    main()
