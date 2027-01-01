"""Offline checks of MCPC notices; no package acquisition or runtime import."""
import hashlib
import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
LICENSE_NAME = "docs/acp-licenses/MCPC-ACP-AI-PROVIDER-MIT.txt"
RECEIPT_NAME = "docs/acp-licenses/MCPC-ACP-PROVENANCE.json"
GO_PATH = "server-go/ai/acp/runtime_code.go"
SOURCE_COMMIT = "abd8d50fef101dd7b930bc612f7131baa8151738"
ROOT_LICENSE_SHA = "749938219373286d16763a4a163c53dbbd0b90e8f4cba56857c965cef337671a"
MCPC_LICENSE_SHA = "aff38e155e1eeb850cacb4617936c7caba9b4adad0a0e581e68d7af183324505"
ORIGINAL_NOTICE_SHA = "0a5742abf46a65066b0b5acda8ea10f1121cf1ecb71f33fa8bc1d4cb4aff76b1"
GO_SHA = "d2a623f0a259e73c6adf7cd747d0489accdb9dd7e66d3426f6e7478a2f7d661c"

def sha(data):
    return hashlib.sha256(data).hexdigest()


class ACPNoticeTests(unittest.TestCase):
    def test_original_alma_license_and_prior_notice_preserved(self):
        self.assertEqual(sha((ROOT / "LICENSE").read_bytes()), ROOT_LICENSE_SHA)
        notice = (ROOT / "NOTICE").read_bytes()
        self.assertEqual(sha(notice[:782]), ORIGINAL_NOTICE_SHA)

    def test_exact_original_mcpc_mit_license_retained(self):
        data = (ROOT / LICENSE_NAME).read_bytes()
        self.assertEqual(len(data), 1066)
        self.assertEqual(sha(data), MCPC_LICENSE_SHA)
        self.assertIn(b"Copyright (c) 2025 mcpc.tech", data)
        self.assertNotEqual(data, (ROOT / "LICENSE").read_bytes())

    def test_root_notice_explicitly_attributes_go_and_package(self):
        addition = (ROOT / "NOTICE").read_bytes()[782:].decode()
        for required in (SOURCE_COMMIT, GO_PATH, "@mcpc-tech/acp-ai-provider@0.2.8",
                         "Copyright (c) 2025 mcpc.tech", LICENSE_NAME):
            with self.subTest(required=required):
                self.assertIn(required, addition)

    def test_receipt_binds_exact_source_and_keeps_release_blocked(self):
        obj = json.loads((ROOT / RECEIPT_NAME).read_bytes())
        self.assertEqual(obj["source_commit"], SOURCE_COMMIT)
        self.assertEqual(obj["license_sha256"], MCPC_LICENSE_SHA)
        self.assertEqual(obj["go_derivative"]["path"], GO_PATH)
        self.assertEqual(obj["go_derivative"]["sha256"], GO_SHA)
        self.assertEqual(sha((ROOT / GO_PATH).read_bytes()), GO_SHA)
        self.assertIs(obj["go_derivative"]["exact_upstream_runtime_except_documented_token_member"], True)
        self.assertEqual(obj["npm_archive"]["file_count"], 17)
        self.assertEqual(obj["npm_archive"]["unpacked_bytes"], 129318)
        self.assertEqual(obj["source_review"]["selected_text_files"], 14)
        self.assertIs(obj["source_review"]["media_or_models_acquired"], False)
        for key in ("application_executed", "dependency_closure_complete",
                    "full_sigstore_trust_verified", "publisher_bundle_byte_reproduced",
                    "runtime_verified", "release_ready"):
            self.assertIs(obj[key], False)


if __name__ == "__main__":
    unittest.main()
