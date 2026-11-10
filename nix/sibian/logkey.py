"""clan vars generator sibian-log: a node's transparency-log keys.

    python3 logkey.py <origin> <out-dir>

Writes what serve.py would create on first start (server/tlog.py, tlog_open)
so the keys exist before the node does and the other nodes of the federation
can be told whom to cosign:

    <out>/log.json      {"origin", "key", "witness_key", "created"}, secret
    <out>/log.vkey      the log's signed-note verifier key, public
    <out>/witness.vkey  the cosignature (0x04) verifier key, public

The formulas are tlog.py's: key ids are the first four bytes of
SHA-256(name "\n" type || key), keys are raw Ed25519 seeds in base64.
"""

import base64
import hashlib
import json
import os
import sys
import time

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey


def raw_seed(sk):
    return sk.private_bytes(serialization.Encoding.Raw, serialization.PrivateFormat.Raw, serialization.NoEncryption())


def raw_pub(sk):
    return sk.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)


def vkey(name, typ, pk):
    kid = hashlib.sha256(name.encode() + b"\n" + bytes([typ]) + pk).digest()[:4]
    return name + "+" + kid.hex() + "+" + base64.b64encode(bytes([typ]) + pk).decode()


def main():
    origin, out = sys.argv[1], sys.argv[2]
    log, wit = Ed25519PrivateKey.generate(), Ed25519PrivateKey.generate()
    meta = {
        "origin": origin,
        "key": base64.b64encode(raw_seed(log)).decode(),
        "witness_key": base64.b64encode(raw_seed(wit)).decode(),
        "created": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
    }
    with open(os.path.join(out, "log.json"), "w", encoding="utf-8") as f:
        json.dump(meta, f, ensure_ascii=False, indent=1)
    with open(os.path.join(out, "log.vkey"), "w", encoding="utf-8") as f:
        f.write(vkey(origin, 0x01, raw_pub(log)))
    wname = origin.split("/")[0] + "/witness"
    with open(os.path.join(out, "witness.vkey"), "w", encoding="utf-8") as f:
        f.write(vkey(wname, 0x04, raw_pub(wit)))


if __name__ == "__main__":
    main()
