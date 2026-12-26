import pathlib
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[3]


class TestSurfaceReadbackContract(unittest.TestCase):
    def test_build_script_and_embed_verifier_share_schema(self):
        build_mjs = (ROOT / "tools" / "build-deploy.mjs").read_text(encoding="utf-8")
        embed_go = (ROOT / "internal" / "web" / "embed.go").read_text(encoding="utf-8")
        for marker in (
            "pitchlab.surface-readback.v3",
            "pitchlab-surface-readback-v3",
            "surface-readback.json",
            "v007_portrait_sha256",
            "readback_sha256",
        ):
            self.assertIn(marker, build_mjs, f"tools/build-deploy.mjs missing {marker}")
            self.assertIn(marker, embed_go, f"internal/web/embed.go missing {marker}")

    def test_client_and_server_envelope_contract_aligned(self):
        engine_js = (ROOT / "dist" / "engine.js").read_text(encoding="utf-8")
        api_js = (ROOT / "dist" / "api.js").read_text(encoding="utf-8")
        env_go = (ROOT / "internal" / "api" / "state_envelope.go").read_text(encoding="utf-8")
        for marker in (
            "X-PitchLab-Expected-State",
            "X-PitchLab-Route-Token",
            "X-PitchLab-Client-Envelope",
            "pitchlab-client-envelope-v5|",
        ):
            self.assertIn(marker, engine_js, f"dist/engine.js missing {marker}")
            self.assertIn(marker, env_go, f"internal/api/state_envelope.go missing {marker}")
        self.assertIn("X-PitchLab-Execution-Epoch", api_js)
        self.assertIn("X-PitchLab-Execution-Epoch", engine_js)


if __name__ == "__main__":
    unittest.main()
