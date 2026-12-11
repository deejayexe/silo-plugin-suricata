import hashlib
import importlib.util
import json
import tempfile
import unittest
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("catalog", ROOT / "scripts/catalog.py")
catalog = importlib.util.module_from_spec(spec)
spec.loader.exec_module(catalog)


class CatalogTests(unittest.TestCase):
    def test_installation_contract(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            for name in catalog.PLUGINS:
                source = json.loads((ROOT / "plugins" / name / "manifest.json").read_text())
                for platform in source["supported_platforms"]:
                    filename = f"{name}-{platform['os']}-{platform['arch']}"
                    (directory / filename).write_bytes(filename.encode())
            catalog.build(directory, "example/suricata", "test-1", "123.1")
            self.assertEqual((directory / "manifest.json").read_bytes(),
                             (directory / "repository.json").read_bytes())
            entries = json.loads((directory / "manifest.json").read_text())["plugins"]
            self.assertEqual({e["manifest"]["plugin_id"] for e in entries},
                             {"silo.surimatrix", "silo.gotify", "community.duplicata-versions", "local.surichat", "local.surimail"})
            for entry in entries:
                manifest = entry["manifest"]
                for platform, binary in entry["binaries"].items():
                    filename = binary["url"].split("/")[-1]
                    self.assertIn("/example/suricata/releases/download/test-1/", binary["url"])
                    self.assertEqual(binary["checksum"], hashlib.sha256((directory / filename).read_bytes()).hexdigest())
                    name = filename.split("-")[0]
                    osname, arch = platform.split("/")
                    with zipfile.ZipFile(directory / f"{name}_{manifest['version']}_{osname}_{arch}.zip") as z:
                        files = {"manifest.json", "plugin"}
                        if name == "surimail":
                            files.add("LICENSE")
                            self.assertEqual(z.read("LICENSE"), (ROOT / "plugins" / name / "LICENSE").read_bytes())
                        self.assertEqual(set(z.namelist()), files)
                        packaged = json.loads(z.read("manifest.json"))
                        self.assertEqual(packaged["checksum"], hashlib.sha256(z.read("plugin")).hexdigest())
                        self.assertEqual(packaged["version"], manifest["version"])
                        self.assertEqual(packaged["supported_platforms"], manifest["supported_platforms"])
                        self.assertTrue(z.getinfo("plugin").external_attr >> 16 & 0o111)
                if manifest["plugin_id"] == "community.duplicata-versions":
                    source_version = (ROOT / "plugins/duplicata/VERSION").read_text().strip()
                    self.assertEqual(manifest["version"], f"{source_version}-dev.123.1")

    def test_missing_binary_prevents_catalog_publication(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(FileNotFoundError):
                catalog.build(tmp, "example/suricata", "test-1", "123.1")
            self.assertFalse((Path(tmp) / "manifest.json").exists())

    def test_stable_catalog_preserves_individual_plugin_versions(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            versions = {}
            for name in catalog.PLUGINS:
                source = json.loads((ROOT / "plugins" / name / "manifest.json").read_text())
                versions[source["plugin_id"]] = source["version"]
                for platform in source["supported_platforms"]:
                    (directory / f"{name}-{platform['os']}-{platform['arch']}").write_bytes(name.encode())
            catalog.build(directory, "example/suricata", "v0.0.1", "123.1", stable=True)
            entries = json.loads((directory / "manifest.json").read_text())["plugins"]
            for entry in entries:
                manifest = entry["manifest"]
                self.assertEqual(manifest["version"], versions[manifest["plugin_id"]])
                self.assertNotIn("-dev", manifest["version"])
                self.assertTrue(all("/v0.0.1/" in b["url"] for b in entry["binaries"].values()))

    def test_invalid_release_metadata_rejected(self):
        for repo, tag, number in [("bad", "test", "123.1"),
                                   ("example/repo", "bad/tag", "123.1"),
                                   ("example/repo", "test", "01.1")]:
            with self.assertRaises(ValueError):
                catalog.build("unused", repo, tag, number)
