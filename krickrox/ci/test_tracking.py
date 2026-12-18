import copy
import unittest

from detect import FIRST_RELEASE_UPSTREAM, FORK, UPSTREAM, selection
from image import amd64_descriptor

D1, D2, D3 = ("sha256:" + c * 64 for c in "abc")
R1, R2 = ("1" * 40, "2" * 40)


class TrackingTests(unittest.TestCase):
    def setUp(self):
        self.up = {
            "digest": D1, "amd64_digest": D2,
            "labels": {
                "org.opencontainers.image.source": UPSTREAM,
                "org.opencontainers.image.revision": R1,
            }
        }
        self.down = {
            "digest": D3,
            "labels": {"org.opencontainers.image.source": FORK},
        }

    def test_bootstrap_tracks_new_upstream_versus_original(self):
        self.assertEqual(selection(self.up, self.down, R2)["changed"], "true")
        self.up["labels"]["org.opencontainers.image.revision"] = FIRST_RELEASE_UPSTREAM
        self.assertEqual(selection(self.up, self.down, R2)["changed"], "false")

    def test_same_digest_skips_and_manual_rebuild_preserves_identity(self):
        self.down["labels"]["io.krickrox.upstream.digest"] = D1
        a = selection(self.up, self.down, R2)
        b = selection(self.up, self.down, R2, rebuild=True)
        self.assertEqual((a["changed"], b["changed"]), ("false", "true"))
        self.assertEqual(a["version"], b["version"])

    def test_different_digest_advances_even_for_same_commit(self):
        self.down["labels"].update({
            "io.krickrox.upstream.digest": D3, "io.krickrox.upstream.revision": R1,
        })
        self.assertEqual(selection(self.up, self.down, R2)["changed"], "true")

    def test_identity_contains_both_upstream_digest_and_fork_head(self):
        a = selection(self.up, self.down, R1)
        b = selection(self.up, self.down, R2)
        self.assertNotEqual(a["version"], b["version"])
        c = copy.deepcopy(self.up)
        c["digest"] = D2
        self.assertNotEqual(a["version"], selection(c, self.down, R1)["version"])

    def test_rejects_foreign_source_missing_revision_and_bad_digests(self):
        for field, value in [
            ("org.opencontainers.image.source", "https://example.com/silo"),
            ("org.opencontainers.image.revision", "main"),
        ]:
            with self.subTest(field=field):
                up = copy.deepcopy(self.up)
                up["labels"][field] = value
                with self.assertRaises(ValueError):
                    selection(up, self.down, R2)
        self.up["digest"] = "bad"
        with self.assertRaises(ValueError):
            selection(self.up, self.down, R2)

    def test_requires_unambiguous_amd64_in_index(self):
        amd = {"platform": {"os": "linux", "architecture": "amd64"}, "digest": D1}
        attestation = {"platform": {"os": "unknown", "architecture": "unknown"}, "digest": D3}
        self.assertEqual(amd64_descriptor({"manifests": [amd, attestation]}), D1)
        for manifests in ([], [amd, amd], [attestation]):
            with self.assertRaises(ValueError):
                amd64_descriptor({"manifests": manifests})
