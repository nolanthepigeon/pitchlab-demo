import importlib.util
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


class TestPRChangeScope(unittest.TestCase):
    def test_unclassified_path_fails_closed(self):
        cls = load_mod("classify_pr_changes", "classify-pr-changes.py")
        res = cls.classify_paths(["foreign_dir/unknown_file.txt"])
        self.assertFalse(res["ok"])
        self.assertEqual(res["unclassified"], ["foreign_dir/unknown_file.txt"])

    def test_security_and_v007_escalate_to_full_qualification(self):
        planner = load_mod("plan_pr_checks", "plan-pr-checks.py")
        for sample in (
            ["internal/defense/guard.go"],
            ["dist/v007/portrait.css"],
            ["contracts/ivkp/v1/sealed-manifest.json"],
            [".github/workflows/pr-affected.yml"],
        ):
            plan = planner.plan_checks(sample)
            self.assertTrue(plan["ok"])
            self.assertTrue(plan["full_qualification_required"], f"expected escalation for {sample}")
            self.assertEqual(len(plan["go_test_groups"]), 7)

    def test_service_core_selects_required_lanes(self):
        planner = load_mod("plan_pr_checks", "plan-pr-checks.py")
        plan = planner.plan_checks(["internal/service/state_fence.go"])
        self.assertTrue(plan["ok"])
        self.assertFalse(plan["full_qualification_required"])
        self.assertIn("api_and_service", plan["go_test_groups"])
        self.assertIn("contracts", plan["go_test_groups"])


if __name__ == "__main__":
    unittest.main()
