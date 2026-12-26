import pathlib
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[3]
WORKFLOWS = ROOT / ".github" / "workflows"


class TestCITriggerPolicy(unittest.TestCase):
    REQUIRED_WORKFLOWS = (
        "full-offline-qualification.yml",
        "ivkp-surface-contract.yml",
        "ci-change-scope.yml",
        "pr-affected.yml",
        "i01-control-plane.yml",
        "admin-frontend.yml",
    )

    def test_all_required_workflows_exist(self):
        for wf in self.REQUIRED_WORKFLOWS:
            p = WORKFLOWS / wf
            self.assertTrue(p.is_file(), f"missing workflow: {wf}")
            txt = p.read_text(encoding="utf-8")
            self.assertIn("pull_request:", txt, f"workflow {wf} must trigger on pull_request")

    def test_qualification_workflow_invokes_master_runner(self):
        txt = (WORKFLOWS / "full-offline-qualification.yml").read_text(encoding="utf-8")
        self.assertIn("tools/ci/run-affected-contracts.py", txt)

    def test_change_scope_workflow_invokes_classifier_and_planner(self):
        txt = (WORKFLOWS / "ci-change-scope.yml").read_text(encoding="utf-8")
        self.assertIn("tools/ci/classify-pr-changes.py", txt)
        self.assertIn("tools/ci/plan-pr-checks.py", txt)


if __name__ == "__main__":
    unittest.main()
