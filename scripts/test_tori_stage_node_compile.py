#!/usr/bin/env python3
"""No app execution. Negative stage-boundary tests; opt-in real compiler proof."""
import json
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
SCRIPT = HERE / 'tori_stage_node_compile.py'
NODE = Path(os.environ.get('TORI_REVIEWED_NODE', subprocess.check_output(['which', 'node'], text=True).strip()))
NODE_SHA='33a44002e9325102d5c6b62ded489d780fa5de598991538bc3c83187718ce48f'
DRIVER=HERE/'tori_stage_node_compile.mjs'
MANIFEST=HERE/'tori_stage_node_compile_sources.json'
file_sha=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
REF = subprocess.check_output(['git', '-C', str(ROOT), 'rev-parse', 'HEAD'], text=True).strip()

class CompileStageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='tori-node-compile-test-')
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        self.output = self.base / 'stage'
        self.evidence = self.base / 'evidence'
        self.compiler = self.base / 'compiler'
        self.compiler.mkdir()

    def run_stage(self, *args, compiler=None):
        return subprocess.run([
            sys.executable, str(SCRIPT), '--source-commit', REF,
            '--compiler-dir', str(compiler or self.compiler),
            '--node', str(NODE), '--node-sha256', NODE_SHA,
            '--python-sha256', file_sha(SCRIPT), '--driver-sha256', file_sha(DRIVER),
            '--source-manifest-sha256', file_sha(MANIFEST), '--output', str(self.output),
            '--evidence', str(self.evidence), *args],
            capture_output=True, text=True, timeout=180)

    def assert_blocked(self, result, message):
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn(message, result.stderr)
        self.assertFalse((self.evidence / 'compile-receipt.json').exists())

    def test_non_commit_or_short_ref_denied_before_outputs(self):
        result = self.run_stage('--source-commit', REF[:7])
        self.assert_blocked(result, 'full 40-character Git commit')
        self.assertFalse(self.output.exists())
        self.assertFalse(self.evidence.exists())

    def test_existing_output_is_not_overwritten(self):
        self.output.mkdir()
        sentinel = self.output / 'untouched'
        sentinel.write_text('existing')
        result = self.run_stage()
        self.assert_blocked(result, 'already exists')
        self.assertEqual(sentinel.read_text(), 'existing')
        self.assertFalse(self.evidence.exists())

    def test_missing_exact_compiler_denied(self):
        result = self.run_stage()
        self.assert_blocked(result, 'compiler artifact missing')
        self.assertFalse(self.output.exists())
        self.assertFalse(self.evidence.exists())

    def test_wrong_compiler_integrity_denied_before_tar_parse(self):
        (self.compiler / 'esbuild.tgz').write_bytes(b'not a tarball')
        result = self.run_stage()
        self.assert_blocked(result, 'lock integrity mismatch')
        self.assertFalse(self.output.exists())
        self.assertFalse(self.evidence.exists())

    def test_evidence_cannot_overlap_output(self):
        result = self.run_stage('--evidence', str(self.output / 'evidence'))
        self.assert_blocked(result, 'stage paths overlap')
        self.assertFalse(self.output.exists())

    def test_output_inside_repo_denied(self):
        self.output = ROOT / 'scripts' / 'unwritten-test-output'
        result = self.run_stage()
        self.assert_blocked(result, 'outside the repository')
        self.assertFalse(self.output.exists())

    def test_unreviewed_node_pin_rejected_before_execution(self):
        fake=self.base/'not-node'
        sentinel=self.base/'executed'
        fake.write_text(f'#!/bin/sh\ntouch "{sentinel}"\n')
        fake.chmod(0o700)
        result=self.run_stage('--node',str(fake),'--node-sha256','0'*64)
        self.assert_blocked(result,'Node host digest')
        self.assertFalse(sentinel.exists())
        self.assertFalse(self.evidence.exists())

    def test_dirty_js_driver_digest_rejected_before_execution(self):
        result=self.run_stage('--driver-sha256','0'*64)
        self.assert_blocked(result,'tooling digest mismatch')
        self.assertFalse(self.evidence.exists())

    def test_dirty_source_manifest_digest_rejected_before_execution(self):
        result=self.run_stage('--source-manifest-sha256','0'*64)
        self.assert_blocked(result,'tooling digest mismatch')
        self.assertFalse(self.evidence.exists())

    @unittest.skipUnless(os.environ.get('TORI_ESBUILD_EVIDENCE_DIR') and os.environ.get('TORI_REVIEWED_NODE'), 'set verified compiler archives and exact reviewed Node host for actual compile-only test')
    def test_mismatched_node_bytes_rejected_before_execution(self):
        fake=self.base/'not-node'
        sentinel=self.base/'executed'
        fake.write_text(f'#!/bin/sh\ntouch "{sentinel}"\n')
        fake.chmod(0o700)
        result=self.run_stage('--node',str(fake),compiler=Path(os.environ['TORI_ESBUILD_EVIDENCE_DIR']))
        self.assert_blocked(result,'Node host digest mismatch')
        self.assertFalse(sentinel.exists())
        self.assertFalse(self.evidence.exists())

    @unittest.skipUnless(os.environ.get('TORI_ESBUILD_EVIDENCE_DIR') and os.environ.get('TORI_REVIEWED_NODE'), 'set verified compiler archives and exact reviewed Node host for actual compile-only test')
    def test_actual_split_stage_digests_and_eager_guard(self):
        import hashlib
        result = self.run_stage(compiler=Path(os.environ['TORI_ESBUILD_EVIDENCE_DIR']))
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        receipt = json.loads((self.evidence / 'compile-receipt.json').read_text())
        self.assertEqual(receipt['source_commit'], REF)
        self.assertEqual(receipt['target'], 'linux-x64')
        self.assertFalse(receipt['release_ready'])
        self.assertFalse(receipt['runtime_executed'])
        self.assertFalse(receipt['dependency_closure']['resolution_complete'])
        self.assertEqual(receipt['dependency_closure']['external_specifiers'], receipt['dependency_closure']['unresolved_specifiers'])
        roles = [f['role'] for f in receipt['files']]
        self.assertEqual(roles.count('node-server'), 1)
        self.assertEqual(roles.count('node-worker'), 7)
        self.assertGreater(roles.count('node-chunk'), 0)
        names = {x['path'] for x in receipt['files']}
        self.assertEqual(names, {str(f.relative_to(self.output)) for f in self.output.rglob('*') if f.is_file()})
        for row in receipt['files']:
            b = (self.output / row['path']).read_bytes()
            self.assertEqual(len(b), row['size'])
            self.assertEqual(hashlib.sha256(b).hexdigest(), row['sha256'])
        audit = json.loads((self.evidence / 'static-traversal.json').read_text())
        self.assertEqual(audit['eager_third_party'], [])
        self.assertFalse(audit['server_dynamic_chunk_eager'])
        self.assertEqual(audit['worker_count'], 7)
        # Compiler artifacts must be byte-identical even if the private
        # staging/work directory changes; no absolute virtual source paths.
        first_receipt=(self.evidence/'compile-receipt.json').read_bytes()
        self.output=self.base/'stage-second'
        self.evidence=self.base/'evidence-second'
        second=self.run_stage(compiler=Path(os.environ['TORI_ESBUILD_EVIDENCE_DIR']))
        self.assertEqual(second.returncode,0,second.stdout+second.stderr)
        self.assertEqual(first_receipt,(self.evidence/'compile-receipt.json').read_bytes())

class GitPinningTests(unittest.TestCase):
    """Synthetic local object database only; no network and no inherited hooks."""
    def setUp(self):
        import importlib.util
        self.tmp=tempfile.TemporaryDirectory(prefix='tori-git-pin-test-')
        self.addCleanup(self.tmp.cleanup)
        self.repo=Path(self.tmp.name)/'repo'
        self.repo.mkdir()
        self.env={'HOME':str(self.repo),'PATH':'','LANG':'C','GIT_CONFIG_NOSYSTEM':'1',
                  'GIT_CONFIG_GLOBAL':'/dev/null','GIT_ALLOW_PROTOCOL':'','GIT_NO_LAZY_FETCH':'1'}
        self.git('init','-q','-b','main')
        (self.repo/'source.ts').write_text('export const original=1;\n')
        self.git('add','source.ts')
        self.git('-c','user.name=Test','-c','user.email=test@example.invalid','commit','-qm','original')
        self.original=self.git('rev-parse','HEAD').decode().strip()
        (self.repo/'source.ts').write_text('export const replacement=2;\n')
        self.git('add','source.ts')
        self.git('-c','user.name=Test','-c','user.email=test@example.invalid','commit','-qm','replacement')
        self.replacement=self.git('rev-parse','HEAD').decode().strip()
        self.git('update-ref','refs/heads/main',self.original)
        spec=importlib.util.spec_from_file_location('node_compile_git_tests',SCRIPT)
        self.module=importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.module)
        self.module.ROOT=self.repo

    def git(self,*args):
        return subprocess.check_output(['/usr/bin/git','-C',str(self.repo),*args],env=self.env,timeout=10)

    def test_replace_ref_cannot_change_approved_source_tree(self):
        self.git('replace',self.original,self.replacement)
        self.module.validate_ref(self.original)
        tree=self.module.git_tree(self.original)
        actual=self.module.blob(tree,'source.ts')
        self.assertEqual(actual,b'export const original=1;\n')

    def test_inherited_git_environment_cannot_redirect_objects_or_binary(self):
        from unittest.mock import patch
        with patch.dict(os.environ,{'GIT_DIR':'/nonexistent/alternate-git',
                                   'GIT_OBJECT_DIRECTORY':'/nonexistent/object-store',
                                   'GIT_CONFIG_COUNT':'1','GIT_CONFIG_KEY_0':'core.fsmonitor',
                                   'GIT_CONFIG_VALUE_0':'/nonexistent/external-helper',
                                   'PATH':'/nonexistent'},clear=False):
            self.module.validate_ref(self.original)
            tree=self.module.git_tree(self.original)
            self.assertEqual(self.module.blob(tree,'source.ts'),b'export const original=1;\n')

    def test_corruption_at_approved_tree_oid_is_rejected(self):
        import zlib
        oid=self.git('rev-parse',self.original+'^{tree}').decode().strip()
        replacement_oid=self.git('rev-parse',self.replacement+'^{tree}').decode().strip()
        replacement=self.git('cat-file','tree',replacement_oid)
        loose=self.repo/'.git'/'objects'/oid[:2]/oid[2:]
        loose.chmod(0o600)  # only our disposable synthetic object database
        loose.write_bytes(zlib.compress(f'tree {len(replacement)}\0'.encode()+replacement))
        with self.assertRaisesRegex(self.module.StageError,'Git object hash mismatch|tree binding mismatch|offline Git command failed'):
            self.module.git_tree(self.original)

if __name__ == '__main__':
    unittest.main()
