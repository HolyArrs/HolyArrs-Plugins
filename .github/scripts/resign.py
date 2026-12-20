#!/usr/bin/env python3
"""After a signing key change: re-signs the live plugin lists and blocklist with
the pinned key, counters one up. Entries stay the same, except plugins whose folder
is under plugins/<official|community>/inactive/, which leave the lists.

    resign.py --out SITE --key FILE [--pub FILE] [--previous-pub FILE] [--plugins DIR]

SITE must already hold the live lists (live.sh seed). languages.json is re-signed
by HolyArrs-Languages. Needs the cryptography package. Never prints the key.
"""
import argparse
import base64
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
PLUGIN_LISTS = ("plugins.json", "plugins-linux-arm64.json", "plugins-linux-arm-v7.json")


class Fail(Exception):
    pass


def payload(raw, pub, kind, name):
    from cryptography.exceptions import InvalidSignature
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
    sl = json.loads(raw)
    p, s = base64.b64decode(sl["payload"]), base64.b64decode(sl["signature"])
    try:
        Ed25519PublicKey.from_public_bytes(pub).verify(s, p)
    except InvalidSignature:
        raise Fail(f"{name}: signature does not match the pinned key")
    body = json.loads(p)
    if body.get("kind") != kind:
        raise Fail(f"{name}: kind {body.get('kind')!r}, want {kind!r}")
    return body


def fetch(folder, name):
    p = os.path.join(folder, name)
    if not os.path.exists(p):
        return None
    with open(p, "rb") as f:
        return f.read()


def inactive_ids(plugins_dir):
    """Folder names under plugins/*/inactive/: plugins taken off the lists."""
    out = set()
    if not os.path.isdir(plugins_dir):
        return out
    for group in os.listdir(plugins_dir):
        d = os.path.join(plugins_dir, group, "inactive")
        if os.path.isdir(d):
            out.update(n for n in os.listdir(d) if os.path.isdir(os.path.join(d, n)))
    return out


def sign_body(sk, body):
    p = json.dumps(body, separators=(",", ":")).encode()
    return json.dumps({"payload": base64.b64encode(p).decode(), "signature": base64.b64encode(sk.sign(p)).decode()}).encode()


def cmd_resign(a):
    """After a key change: re-signs every live list with the pinned key, counters one up,
    entries unchanged. Each list must check with the pinned key or the previous one."""
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
    pub = base64.b64decode(open(a.pub, encoding="utf-8").read().strip())
    prev = base64.b64decode(open(a.previous_pub, encoding="utf-8").read().strip())
    sk = Ed25519PrivateKey.from_private_bytes(base64.b64decode(open(a.key, encoding="utf-8").read().strip()))
    if sk.public_key().public_bytes_raw() != pub:
        raise Fail(f"the signing key is not the pinned key in {a.pub}")

    def read(name, kind):
        raw = fetch(a.out, name)
        if raw is None:
            return None
        try:
            return payload(raw, pub, kind, name)
        except Fail:
            return payload(raw, prev, kind, name + " (previous key)")

    bl = read("blocklist.json", "blocklist")
    if bl is None:
        raise Fail("blocklist.json is not in --out; run live.sh seed first")
    blc = bl["counter"] + 1
    files = {"blocklist.json": sign_body(sk, dict(bl, counter=blc))}
    gone = inactive_ids(a.plugins)
    for n in PLUGIN_LISTS:
        p = read(n, "plugins")
        if p is None:
            raise Fail(f"{n} is not in --out; run live.sh seed first")
        entries = p.get("entries") or []
        kept = [e for e in entries if not (isinstance(e, dict) and e.get("id") in gone)]
        for e in entries:
            if e not in kept:
                print(f"{n}: dropped {e.get('id')} {e.get('version')} (inactive)")
        files[n] = sign_body(sk, dict(p, counter=p["counter"] + 1, min_blocklist_counter=blc, entries=kept))
    for n, b in files.items():
        kind = "blocklist" if n == "blocklist.json" else "plugins"
        body = payload(b, pub, kind, n)
        with open(os.path.join(a.out, n), "wb") as f:
            f.write(b)
        print(f"{n}: re-signed, counter {body['counter']}, {len(body.get('entries') or [])} entries")


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--key", required=True)
    ap.add_argument("--pub", default=os.path.join(ROOT, ".github", "keys", "main.pub"))
    ap.add_argument("--plugins", default=os.path.join(ROOT, "plugins"))
    ap.add_argument("--previous-pub", default=os.path.join(ROOT, ".github", "keys", "previous.pub"))
    try:
        cmd_resign(ap.parse_args(argv))
    except Fail as e:
        print("error:", e, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
