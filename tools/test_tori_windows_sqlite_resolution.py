"""Pure contract tests, no archive fetch, package evaluation, app or native load."""
import base64
import hashlib
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import tori_windows_sqlite_resolution as m
import tori_windows_better_sqlite_fixture as base

class ResolutionContract(unittest.TestCase):
    def test_exact_prior_two_archive_pins_and_selected_members(self):
        pins=m.load_pins()
        self.assertEqual([p['package'] for p in pins],['bindings','file-uri-to-path'])
        self.assertEqual([len(p['all_members']) for p in pins],[4,10])
        self.assertEqual([p['archive_size'] for p in pins],[4174,3549])
        self.assertEqual([p['selected_members'] for p in pins],[['LICENSE.md','bindings.js','package.json'],['LICENSE','index.js','package.json']])
        for p in pins:
            self.assertEqual(p['license'],'MIT')
            self.assertEqual(len(base.rows_by_name(p['all_members'])),len(p['all_members']))
        with self.assertRaises(m.Blocked):m.validate_pins(b'{}')

    def test_archive_identity_both_integrity_and_size(self):
        raw=b'bounded synthetic archive body'
        pin={'archive_size':len(raw),'archive_sha256':hashlib.sha256(raw).hexdigest(),
             'archive_integrity':'sha512-'+base64.b64encode(hashlib.sha512(raw).digest()).decode()}
        m.archive_identity(raw,pin)
        for bad in (raw+b'!',b'X'+raw[1:]):
            with self.assertRaises(m.Blocked):m.archive_identity(bad,pin)
        with self.assertRaises(m.Blocked):m.archive_identity(raw,{**pin,'archive_integrity':'sha512-invalid'})

    def test_materialization_only_exact_private_selected_component(self):
        data={'package.json':b'sqlite-manifest','LICENSE':b'sqlite-license',
              **{f'lib/{name}':name.encode() for name in m.WRAPPERS}}
        deps={'bindings':{'LICENSE.md':b'mit','bindings.js':b'source','package.json':b'manifest','README.md':b'not selected'},
              'file-uri-to-path':{'LICENSE':b'mit','index.js':b'source','package.json':b'manifest','test/test.js':b'not selected'}}
        wanted=m.selected_layout(data,deps,b'inert-not-a-native-addon')
        self.assertEqual(len(wanted),22)
        self.assertEqual(sum(p.endswith('.js') for p in wanted),15)
        self.assertEqual(list(p for p in wanted if p.endswith('.node')),['node_modules/better-sqlite3/build/Release/better_sqlite3.node'])
        self.assertFalse(any('README' in p or 'test/' in p or 'prebuild-install' in p for p in wanted))
        with self.assertRaises(m.Blocked):m.selected_layout({k:v for k,v in data.items() if k!='LICENSE'},deps,b'native')
        with tempfile.TemporaryDirectory() as tmp:
            # Windows temp paths may use a noncanonical short/aliased parent.
            # Canonicalize only the newly created synthetic parent, exactly
            # as the hosted fixture canonicalizes its disposable runner root.
            parent=Path(tmp).resolve(strict=True)
            root=parent/'stage'
            m.materialize(root,wanted)
            self.assertEqual(root.resolve(strict=True),root)
            self.assertEqual({p.relative_to(root).as_posix() for p in root.rglob('*') if p.is_file()},set(wanted))
            with self.assertRaises(m.Blocked):m.materialize(root,wanted)
            with self.assertRaises(m.Blocked):m.materialize(parent/'other',{**wanted,'../escape.js':b'bad'})
            self.assertIsInstance(m.directory_inventory(root,wanted),dict)
            # The same existing directory through an unnormalized lexical
            # alias still must be refused; do not weaken production checks.
            alias=root/'..'/root.name
            self.assertNotEqual(alias,root)
            self.assertEqual(alias.resolve(strict=True),root)
            with self.assertRaises(m.Blocked):m.directory_inventory(alias,wanted)
            (root/"node_modules/better-sqlite3/unexpected.js").write_bytes(b"not reviewed")
            with self.assertRaises(m.Blocked):m.directory_inventory(root,wanted)

    def test_exact_resolver_helper_checked_before_eval(self):
        self.assertTrue(callable(base.load_resolution_driver().observe))
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp);marker=root/"executed"
            target=root/"tampered.py"
            raw=base.RESOLUTION_DRIVER.read_bytes()
            code=("from pathlib import Path\nPath("+repr(str(marker))+").write_text('unexpected')\n").encode()
            target.write_bytes(code+b" "*(len(raw)-len(code)))
            with patch.object(base,"RESOLUTION_DRIVER",target):
                with self.assertRaises(base.Refused):base.load_resolution_driver()
            self.assertFalse(marker.exists())

    def test_expected_receipt_does_not_claim_normal_binding_invocation(self):
        expected=m.expected_observation()
        self.assertEqual(expected['literalEdgesResolved'],31)
        self.assertEqual(expected['sourceFilesObserved'],15)
        self.assertEqual(expected['nativeCandidateCount'],13)
        for key in ('packageEvaluated','nativeAddonLoadedByResolver','normalBindingInvoked','runtimeVerified','releaseReady'):
            self.assertIs(expected[key],False)
