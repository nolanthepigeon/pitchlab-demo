import importlib.util
import json
import pathlib
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[3]
CI_DIR = ROOT / "tools" / "ci"


def load_mod(name: str, filename: str):
    spec = importlib.util.spec_from_file_location(name, CI_DIR / filename)
    mod = importlib.util.module_from_spec(spec)
    assert spec and spec.loader
    spec.loader.exec_module(mod)
    return mod


class TestGoTestGroups(unittest.TestCase):
    def test_100_percent_package_coverage_and_no_duplicates(self):
        mod = load_mod("run_go_test_groups", "run-go-test-groups.py")
        cfg = json.loads((CI_DIR / "go-test-groups.json").read_text(encoding="utf-8"))
        missing_or_unknown, dups = mod.validate_group_coverage(cfg)
        self.assertEqual(missing_or_unknown, [], f"unassigned or unknown Go packages: {missing_or_unknown}")
        self.assertEqual(dups, [], f"duplicate Go package assignments: {dups}")
        self.assertGreaterEqual(len(cfg["groups"]), 6)


if __name__ == "__main__":
    unittest.main()
