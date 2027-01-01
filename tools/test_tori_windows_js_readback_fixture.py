import copy
import hashlib
import json
from pathlib import Path
import unittest
from tori_windows_js_readback_fixture import (
    Blocked, COMPILE_MISSING, FIXED, LINUX_NODE_SHA, NOTICES, build_packet, obj, rows, validate_packet,
)


def raw(value):
    return json.dumps(value,sort_keys=True).encode()


def example():
    binding={"repository_id":"1518362903","run_id":"42","run_attempt":"1",
             "source_commit":"1"*40,"source_tree":"2"*40,"version":"0.1.0-dev","lock_sha256":"3"*64}
    chunk="lib/chunk-ABCDEFGH.mjs"
    files={name: b"export {};" for name in FIXED}
    files["lib/server.mjs"]=b'export {}; import("./chunk-ABCDEFGH.mjs");'
    files[chunk]=b'import x from "fixture-unresolved"; throw new Error("never execute");'
    edges={name: [] for name in files}; edges["lib/server.mjs"]=[chunk]
    records={name:{"static":[],"dynamic":edges[name],"builtin":[],"third_party":[]} for name in files}
    records[chunk]["third_party"]=["fixture-unresolved"]
    entries=[{"path":n,"role":FIXED.get(n,"node-chunk"),"sha256":hashlib.sha256(data).hexdigest(),"size":len(data)} for n,data in sorted(files.items())]
    receipt={"schema_version":1,"source_commit":binding["source_commit"],"version":binding["version"],"target":"linux-x64","files":entries,
             "missing":COMPILE_MISSING,"runtime_executed":False,"release_ready":False,
             "dependency_closure":{"resolution_complete":False,"external_specifiers":["fixture-unresolved"],"unresolved_specifiers":["fixture-unresolved"],
                                   "native_dependencies":[],"local_edges":edges}}
    traversal={"source_external_specifiers":["fixture-unresolved"],"emitted_external_specifiers":["fixture-unresolved"],"local_edges":edges,
               "worker_count":7,"server_dynamic_chunk_eager":False,"eager_third_party":[],"records":records,
               "server_dynamic_chunk":chunk,"eager_files":["lib/server.mjs"]}
    provenance={"source_commit":binding["source_commit"],"source_tree":binding["source_tree"],"lock_sha256":binding["lock_sha256"],
                "compiler_host_sha256":LINUX_NODE_SHA,"compiler_host_version":"v24.24.0","git_raw_commit_and_tree_rehashed":True,
                "application_execution":False,"dependency_acquisition":False}
    notices={path: ("Synthetic notice "+path).encode() for path in NOTICES}
    return binding,receipt,traversal,provenance,files,notices


class TransferContract(unittest.TestCase):
    def setUp(self):
        self.binding,self.receipt,self.traversal,self.provenance,self.files,self.notices=example()
        self.packet=build_packet(self.binding,raw(self.receipt),raw(self.provenance),raw(self.traversal),self.files,self.notices)

    def fail_packet(self,change):
        x=copy.deepcopy(self.packet);change(x)
        with self.assertRaises((Blocked,ValueError,KeyError,TypeError)):
            validate_packet(x,self.binding,self.notices)

    def fail_rows(self,change):
        r=copy.deepcopy(self.receipt);t=copy.deepcopy(self.traversal);p=copy.deepcopy(self.provenance)
        change(r,t,p)
        with self.assertRaises((Blocked,ValueError,KeyError,TypeError)):
            rows(r,t,p,self.binding)

    def test_good_round_trip_source_only(self):
        rec,_,files=validate_packet(self.packet,self.binding,self.notices)
        self.assertEqual(files,self.files)
        self.assertEqual(rec["target"],"linux-x64")
        self.assertEqual(rec["version"],"0.1.0-dev")
        self.assertFalse(self.packet["release_ready"])

    def test_relabel_target_commit_version_or_run(self):
        for k,v in [("producer_target","windows-x64"),("release_ready",True),("runtime_verified",True)]:
            with self.subTest(k=k):
                self.fail_packet(lambda x:x.__setitem__(k,v))
        for k,v in [("run_attempt","2"),("run_id","43"),("version","0.1.0"),("source_tree","0"*40),("source_commit","0"*40)]:
            with self.subTest(k=k):
                self.fail_packet(lambda x:x["binding"].__setitem__(k,v))
        self.fail_rows(lambda r,t,p:r.__setitem__("target","windows-x64"))
        self.fail_rows(lambda r,t,p:r.__setitem__("version","0.1.0"))
        self.fail_rows(lambda r,t,p:p.__setitem__("compiler_host_sha256","0"*64))

    def test_member_body_digest_notice_and_size(self):
        self.fail_packet(lambda x:x["files"][0].__setitem__("base64","AAAA"))
        self.fail_packet(lambda x:x["files"][0].__setitem__("size",8*1024**2+1))
        self.fail_packet(lambda x:x["files"][0].__setitem__("sha256","0"*64))
        self.fail_packet(lambda x:x["notices"].pop())
        self.fail_packet(lambda x:x["notices"][0].__setitem__("path","private.env"))
        self.fail_packet(lambda x:x["notices"][0].__setitem__("base64","AAAA"))

    def test_extra_duplicate_traversal_and_wrong_roles(self):
        self.fail_packet(lambda x:x["files"].append(x["files"][0]))
        self.fail_packet(lambda x:x["files"][0].__setitem__("path","../private.txt"))
        self.fail_packet(lambda x:x["files"][0].__setitem__("role","native-dependency"))
        self.fail_rows(lambda r,t,p:r["files"][0].__setitem__("path","lib/CON.mjs"))
        self.fail_rows(lambda r,t,p:r["files"][0].__setitem__("path","lib/chunk-abcdefgh.mjs"))
        self.fail_rows(lambda r,t,p:r.__setitem__("files",[f for f in r["files"] if f["path"]!="lib/messageScan.worker.js"]))

    def test_forged_static_entry_graph_and_readiness(self):
        self.fail_rows(lambda r,t,p:r["dependency_closure"].__setitem__("resolution_complete",True))
        self.fail_rows(lambda r,t,p:t["records"]["lib/server.mjs"]["third_party"].append("fixture-unresolved"))
        self.fail_rows(lambda r,t,p:t.__setitem__("server_dynamic_chunk_eager",True))
        self.fail_rows(lambda r,t,p:t["records"]["lib/server.mjs"]["dynamic"].clear())
        self.fail_rows(lambda r,t,p:t["local_edges"]["lib/server.mjs"].append("lib/unlisted.mjs"))

    def test_workflow_uses_only_exact_same_run_artifact_id_and_read_permission(self):
        workflow=(Path(__file__).resolve().parent.parent/".github/workflows/tori-windows-js-readback-fixture.yml").read_text()
        self.assertIn("permissions:\n  contents: read",workflow)
        self.assertIn("artifact-ids: ${{ needs.reviewed-linux-producer.outputs.artifact_id }}",workflow)
        self.assertIn("merge-multiple: true",workflow)
        self.assertIn("retention-days: 1",workflow)
        self.assertIn("upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02",workflow)
        self.assertIn("download-artifact@d3f86a106a0bac45b974a628896c90dbdf5c8093",workflow)
        self.assertNotIn("pull_request_target",workflow)
        self.assertNotIn("contents: write",workflow)
        self.assertNotIn("secrets.",workflow)
        self.assertIn("github.event.pull_request.head.repo.id == 1518362903",workflow)

    def test_duplicate_json_key_is_rejected(self):
        with self.assertRaises(Blocked):
            obj(b'{"source":"first","source":"second"}')


if __name__=="__main__":
    unittest.main()
