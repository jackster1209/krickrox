import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from locales import apply_overlay


class LocaleOverlayTest(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.policy = "web.admin.playbackPolicy.title"
        self.locales = self.root / "web/src/locales"
        self.generated = self.root / "krickrox/catalog/generated"
        self.locales.mkdir(parents=True)
        self.generated.mkdir(parents=True)
        (self.generated.parent / "en.json").write_text('{"title":"Policy"}')
        self.keys = self.locales / "keys.ts"
        self.keys.write_text('export type MessageKey =\n  | "web.new.last";\n\nexport interface AppLocale {}\n')
        self.original = {"web.new.last": [{"type": 1, "value": "year"}]}
        self.text = {"en": "Policy", "en-XA": "⟦Þöļîçý~~⟧", "ar-XB": "\u200f\u202ePolicy\u202c"}
        for tag, text in self.text.items():
            (self.locales / f"{tag}.json").write_text(json.dumps(self.original, indent=2) + "\n")
            (self.generated / f"{tag}.json").write_text(
                json.dumps({self.policy: [{"type": 0, "value": text}]}, indent=2) + "\n"
            )

    def test_upcoming_is_opt_in_and_validates_every_fragment(self):
        catalog = self.generated.parent / "upcoming"
        (catalog / "generated").mkdir(parents=True)
        (catalog / "en.json").write_text('{"tab":"Upcoming"}')
        key = "web.admin.upcomingRequests.tab"
        for tag in self.text:
            data = {key: [{"type": 0, "value": "Upcoming"}]}
            (catalog / "generated" / f"{tag}.json").write_text(json.dumps(data, indent=2) + "\n")
        before = self.snapshot()
        apply_overlay(self.root)
        self.assertNotIn(key, self.keys.read_text())
        for path, content in before.items():
            path.write_bytes(content)
        bad = catalog / "generated/ar-XB.json"
        original = bad.read_bytes()
        bad.write_text("{}")
        with self.assertRaisesRegex(ValueError, "Incomplete"):
            apply_overlay(self.root, upcoming=True)
        self.assertEqual(before, self.snapshot())
        bad.write_bytes(original)
        clash = self.locales / "de.json"
        clash.write_text(json.dumps({key: []}))
        with self.assertRaisesRegex(ValueError, "collision"):
            apply_overlay(self.root, upcoming=True)
        clash.unlink()
        apply_overlay(self.root, upcoming=True)
        self.assertIn(key, self.keys.read_text())
        for tag in self.text:
            self.assertIn(key, json.loads((self.locales / f"{tag}.json").read_text()))

    def test_engine_is_opt_in_and_validates_every_fragment(self):
        catalog = self.generated.parent / "engine"
        (catalog / "generated").mkdir(parents=True)
        (catalog / "en.json").write_text('{"tab":"Engine"}')
        key = "web.admin.playbackEngine.tab"
        for tag in self.text:
            data = {key: [{"type": 0, "value": "Engine"}]}
            (catalog / "generated" / f"{tag}.json").write_text(json.dumps(data, indent=2) + "\n")
        before = self.snapshot()
        apply_overlay(self.root)
        self.assertNotIn(key, self.keys.read_text())
        for path, content in before.items():
            path.write_bytes(content)
        bad = catalog / "generated/ar-XB.json"
        original = bad.read_bytes()
        bad.write_text("{}")
        with self.assertRaisesRegex(ValueError, "Incomplete"):
            apply_overlay(self.root, engine=True)
        self.assertEqual(before, self.snapshot())
        bad.write_bytes(original)
        clash = self.locales / "de.json"
        clash.write_text(json.dumps({key: []}))
        with self.assertRaisesRegex(ValueError, "collision"):
            apply_overlay(self.root, engine=True)
        clash.unlink()
        apply_overlay(self.root, engine=True)
        self.assertIn(key, self.keys.read_text())
        for tag in self.text:
            self.assertIn(key, json.loads((self.locales / f"{tag}.json").read_text()))

    def test_new_upstream_tail_and_placeholder_survive(self):
        apply_overlay(self.root)
        for tag, text in self.text.items():
            messages = json.loads((self.locales / f"{tag}.json").read_text())
            self.assertEqual(messages.pop(self.policy), [{"type": 0, "value": text}])
            self.assertEqual(messages, self.original)
        self.assertIn(f'  | "web.new.last"\n  | "{self.policy}";', self.keys.read_text())
        self.assertIn("export interface AppLocale {}", self.keys.read_text())
        with self.assertRaisesRegex(ValueError, "collision"):
            apply_overlay(self.root)

    def test_collision_in_one_translation_stops_before_writes(self):
        (self.locales / "fr.json").write_text(json.dumps({self.policy: []}))
        before = self.snapshot()
        with self.assertRaisesRegex(ValueError, "collision"):
            apply_overlay(self.root)
        self.assertEqual(before, self.snapshot())

    def test_incomplete_pseudo_locale_or_changed_key_type_stops_before_writes(self):
        for path in (self.generated / "ar-XB.json", self.keys):
            original = path.read_bytes()
            path.write_text("{}")
            before = self.snapshot()
            with self.assertRaises(ValueError):
                apply_overlay(self.root)
            self.assertEqual(before, self.snapshot())
            path.write_bytes(original)

    def test_symlink_cannot_redirect_the_write(self):
        target = self.root / "elsewhere.ts"
        self.keys.rename(target)
        self.keys.symlink_to(target)
        before = self.snapshot()
        with self.assertRaisesRegex(ValueError, "regular file"):
            apply_overlay(self.root)
        self.assertEqual(before, self.snapshot())

    def snapshot(self):
        return {path: path.read_bytes() for path in self.locales.iterdir()}
