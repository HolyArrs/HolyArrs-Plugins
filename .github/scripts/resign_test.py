"""resign.py with throwaway keys."""
import base64
import json
import os
import sys
import tempfile
import unittest

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import resign  # noqa: E402


class ResignTest(unittest.TestCase):
    def test_every_list_moves_to_the_new_key(self):
        with tempfile.TemporaryDirectory() as d:
            old, new = Ed25519PrivateKey.generate(), Ed25519PrivateKey.generate()
            for name, raw in (("k", new.private_bytes_raw()), ("new.pub", new.public_key().public_bytes_raw()),
                              ("old.pub", old.public_key().public_bytes_raw())):
                with open(os.path.join(d, name), "w") as f:
                    f.write(base64.b64encode(raw).decode())
            entry = [{"id": "x", "version": "1.0.0"}]
            os.makedirs(os.path.join(d, "plugins", "community", "inactive", "gone"))
            with open(os.path.join(d, "blocklist.json"), "wb") as f:
                f.write(resign.sign_body(old, {"kind": "blocklist", "counter": 3, "entries": []}))
            for n in resign.PLUGIN_LISTS:
                with open(os.path.join(d, n), "wb") as f:
                    f.write(resign.sign_body(old, {"kind": "plugins", "counter": 4, "min_blocklist_counter": 3, "entries": entry + [{"id": "gone", "version": "2.0.0"}]}))
            args = ["--out", d, "--key", os.path.join(d, "k"), "--pub", os.path.join(d, "new.pub"),
                    "--previous-pub", os.path.join(d, "old.pub"), "--plugins", os.path.join(d, "plugins")]
            self.assertEqual(resign.main(args), 0)
            pub = new.public_key().public_bytes_raw()
            for n in resign.PLUGIN_LISTS:
                with open(os.path.join(d, n), "rb") as f:
                    p = resign.payload(f.read(), pub, "plugins", n)
                self.assertEqual((p["counter"], p["min_blocklist_counter"], p["entries"]), (5, 4, entry))


if __name__ == "__main__":
    unittest.main()
