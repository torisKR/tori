"""Synthetic archives only; no package manager, Node or package evaluation."""
import base64
import hashlib
import io
import json
from pathlib import Path
import stat
import tarfile
import tempfile
import unittest

import tori_lock_snapshot_materializer as m

def sha(b):return hashlib.sha256(b).hexdigest()
def archive(path,name,version,dependencies=None,extra=None,package_extra=None,unsafe=None):
    package={'name':name,'version':version,'license':'MIT','main':'index.js','dependencies':dependencies or {}}
    package.update(package_extra or {})
    files={'package.json':json.dumps(package).encode(),'LICENSE':b'MIT License\nSynthetic test notice\n','index.js':b'module.exports = 0;\n'}
    files.update(extra or {})
    with tarfile.open(path,'w:gz') as t:
        for n,b in files.items():
            info=tarfile.TarInfo('package/'+n);info.size=len(b);info.mode=0o755
            t.addfile(info,io.BytesIO(b))
        if unsafe:
            t.addfile(unsafe)
    data=path.read_bytes()
    return {'name':name,'version':version,'archive_path':path,'archive_bytes':len(data),
            'archive_sha256':sha(data),'archive_sha512_integrity':'sha512-'+base64.b64encode(hashlib.sha512(data).digest()).decode(),
            'members':[{'path':n,'size':len(b),'sha256':sha(b),'kind':'regular-utf8-text'} for n,b in files.items()],
            'license':{'spdx':'MIT','notices':[{'path':'LICENSE','sha256':sha(files['LICENSE']),'size':len(files['LICENSE'])}]},
            'package_json_dependencies':dependencies or {},'registry_signature_verified':True,'lifecycle_scripts':{}}

class MaterializerTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory(prefix='lock-snapshot-test-')
        self.addCleanup(self.tmp.cleanup)
        self.root=Path(self.tmp.name)
        self.inputs=self.root/'inputs';self.inputs.mkdir(mode=0o700)
        self.outputs=self.root/'outputs';self.outputs.mkdir(mode=0o700)
        self.a=archive(self.inputs/'a.tgz','a','1.0.0',{'b':'^1'})
        self.b=archive(self.inputs/'b.tgz','b','1.0.0')
        self.a['snapshot']='a@1.0.0(peer@1.0.0)'
        self.b['snapshot']='b@1.0.0'
        self.a['snapshot_dependencies']={'b':'1.0.0','peer':'1.0.0'}
        self.b['snapshot_dependencies']={}
        self.lock={'packages':{'a@1.0.0':{'resolution':{'integrity':self.a['archive_sha512_integrity']}},
                     'b@1.0.0':{'resolution':{'integrity':self.b['archive_sha512_integrity']}},
                     'peer@1.0.0':{'resolution':{'integrity':'sha512-'+base64.b64encode(bytes(64)).decode()}}},
                   'snapshots':{'a@1.0.0(peer@1.0.0)':{'dependencies':{'b':'1.0.0','peer':'1.0.0'}},'b@1.0.0':{},'peer@1.0.0':{}},
                   'importers':{'.':{'dependencies':{'a':{'specifier':'1.0.0','version':'1.0.0(peer@1.0.0)'}}}}}
        self.context=m.validate_graph(self.lock,{'dependencies':{'a':'1.0.0'}},{'a':self.a['snapshot']},{},set(self.lock['snapshots']))
    def output(self,*packages,complete=False):
        return m.materialize(self.context,list(packages),self.outputs/'out',require_complete=complete,source_info={'scope':'synthetic'})
    def test_partial_known_exact_edges_and_no_node_modules(self):
        result=self.output(self.a,self.b)
        self.assertFalse(result['release_ready'])
        self.assertFalse(result['resolution_complete'])
        self.assertEqual(result['missing_snapshots'],['peer@1.0.0'])
        edges=result['snapshots'][self.a['snapshot']]['edges']
        self.assertEqual({e['alias']:e['state'] for e in edges},{'b':'materialized','peer':'not-materialized'})
        self.assertFalse(list((self.outputs/'out').rglob('node_modules')))
        self.assertFalse(any(p.is_symlink() for p in (self.outputs/'out').rglob('*')))
        for f in (self.outputs/'out').rglob('*'):
            if f.is_file():self.assertEqual(stat.S_IMODE(f.stat().st_mode),0o400)
    def test_require_complete_rejects_partial_before_write(self):
        with self.assertRaisesRegex(m.MaterializerError,'missing snapshots'):
            self.output(self.a,self.b,complete=True)
        self.assertFalse((self.outputs/'out').exists())
    def test_unknown_exact_edge_rejected(self):
        self.lock['snapshots'][self.a['snapshot']]['dependencies']['b']='2.0.0'
        with self.assertRaisesRegex(m.MaterializerError,'unknown exact dependency'):
            m.validate_graph(self.lock,{'dependencies':{'a':'1.0.0'}},{'a':self.a['snapshot']},{},set(self.lock['snapshots']))
    def test_peer_identity_not_flattened(self):
        self.lock['packages']['peer@2.0.0']=self.lock['packages']['peer@1.0.0']
        snap='a@1.0.0(peer@2.0.0)'
        self.lock['snapshots'][snap]={'dependencies':{'b':'1.0.0','peer':'2.0.0'}}
        self.lock['snapshots']['peer@2.0.0']={}
        self.lock['importers']['.']['dependencies']['other']={'specifier':'npm:a@1.0.0','version':snap}
        context=m.validate_graph(self.lock,{'dependencies':{'a':'1.0.0','other':'npm:a@1.0.0'}},{'a':self.a['snapshot'],'other':snap},{},set(self.lock['snapshots']))
        second={**self.a,'snapshot':snap,'snapshot_dependencies':{'b':'1.0.0','peer':'2.0.0'}}
        result=m.materialize(context,[self.a,second,self.b],self.outputs/'out',source_info={'scope':'synthetic'})
        first=result['snapshots'][self.a['snapshot']];second=result['snapshots'][snap]
        self.assertNotEqual(first['instance_path'],second['instance_path'])
        self.assertEqual([e['target_snapshot'] for e in first['edges'] if e['alias']=='peer'],['peer@1.0.0'])
        self.assertEqual([e['target_snapshot'] for e in second['edges'] if e['alias']=='peer'],['peer@2.0.0'])
    def test_unknown_snapshot_cannot_be_materialized(self):
        bad={**self.a,'snapshot':'unapproved@99.0.0'}
        with self.assertRaisesRegex(m.MaterializerError,'snapshot not selected'):
            self.output(bad)
    def test_archive_tampering_denied(self):
        self.a['archive_path'].write_bytes(b'wrong')
        with self.assertRaisesRegex(m.MaterializerError,'archive digest'):
            self.output(self.a)
    def test_traversal_member_denied(self):
        bad=archive(self.inputs/'bad.tgz','b','1.0.0',extra={'../escape.js':b'bad'})
        self.lock['packages']['b@1.0.0']['resolution']['integrity']=bad['archive_sha512_integrity']
        with self.assertRaisesRegex(m.MaterializerError,'unsafe package path'):
            m.verify_archive({**bad,'snapshot':'b@1.0.0','snapshot_dependencies':{}},self.lock,'b@1.0.0')
    def test_symlink_member_denied(self):
        symlink=tarfile.TarInfo('package/sneaky.js');symlink.type=tarfile.SYMTYPE;symlink.linkname='/etc/passwd'
        bad=archive(self.inputs/'bad.tgz','b','1.0.0',unsafe=symlink)
        self.lock['packages']['b@1.0.0']['resolution']['integrity']=bad['archive_sha512_integrity']
        with self.assertRaisesRegex(m.MaterializerError,'nonregular archive member'):
            m.verify_archive({**bad,'snapshot':'b@1.0.0','snapshot_dependencies':{}},self.lock,'b@1.0.0')
    def test_license_and_lifecycle_and_export_escape(self):
        for kwargs,expected in [
            ({'package_extra':{'scripts':{'postinstall':'run-untrusted'}}},'lifecycle'),
            ({'package_extra':{'exports':{'.':'../escape.js'}}},'unsafe package path'),
            ({'extra':{'addon.node':b'\x7fELF'}},'unapproved text path'),
            ({'extra':{'node_modules/injected/index.js':b'x'}},'unsafe package path'),
        ]:
            bad=archive(self.inputs/'bad.tgz','b','1.0.0',**kwargs);self.lock['packages']['b@1.0.0']['resolution']['integrity']=bad['archive_sha512_integrity']
            with self.assertRaisesRegex(m.MaterializerError,expected):
                m.verify_archive({**bad,'snapshot':'b@1.0.0','snapshot_dependencies':{}},self.lock,'b@1.0.0')
        bad={**self.b,'license':{'spdx':'MIT','notices':[]}}
        self.lock['packages']['b@1.0.0']['resolution']['integrity']=self.b['archive_sha512_integrity']
        with self.assertRaisesRegex(m.MaterializerError,'license notice'):
            m.verify_archive(bad,self.lock,'b@1.0.0')
    def test_documented_prepublish_only_inert_and_unreviewed_rejected(self):
        command='documented publish-time build only'
        reviewed=archive(self.inputs/'prepublish.tgz','b','1.0.0',package_extra={'scripts':{'prepublishOnly':command}})
        self.lock['packages']['b@1.0.0']['resolution']['integrity']=reviewed['archive_sha512_integrity']
        reviewed.update({'snapshot':'b@1.0.0','snapshot_dependencies':{},'lifecycle_scripts':{'prepublishOnly':command}})
        proof=m.verify_archive(reviewed,self.lock,'b@1.0.0')
        self.assertIn('package.json',proof['files'])
        with self.assertRaisesRegex(m.MaterializerError,'lifecycle'):
            m.verify_archive({**reviewed,'lifecycle_scripts':{}},self.lock,'b@1.0.0')
    def test_supplemental_notice_preserved_outside_package_and_verify(self):
        notice=self.inputs/'apache.txt';notice.write_bytes(b'Apache License synthetic reviewed notice\n')
        record={'path':'reviewed/apache.txt','sha256':sha(notice.read_bytes()),'size':notice.stat().st_size}
        self.a['license']={**self.a['license'],'supplemental_notices':[record]}
        self.a['supplemental_notice_inputs']=[{**record,'source_path':notice}]
        result=self.output(self.a)
        row=result['snapshots'][self.a['snapshot']]['supplemental_notice_files'][0]
        self.assertTrue(row['path'].startswith('notices/'))
        self.assertEqual((self.outputs/'out'/row['path']).read_bytes(),notice.read_bytes())
        self.assertNotIn('reviewed/apache.txt',[f['path'] for f in result['snapshots'][self.a['snapshot']]['files']])
        digest=sha((self.outputs/'out'/'manifest.json').read_bytes())
        proof=m.verify_stage(self.outputs/'out',digest)
        self.assertTrue(proof['exact_inventory_verified'])
        self.assertEqual(proof['materialized_snapshots'],1)
    def test_stage_unlisted_file_and_tamper_rejected(self):
        result=self.output(self.a)
        stage=self.outputs/'out';digest=sha((stage/'manifest.json').read_bytes())
        extra=stage/'extra';extra.write_text('unexpected');extra.chmod(0o400)
        with self.assertRaisesRegex(m.MaterializerError,'unlisted'):
            m.verify_stage(stage,digest)
        extra.unlink()  # disposable synthetic fixture only
        p=stage/result['snapshots'][self.a['snapshot']]['instance_path']/'index.js'
        p.chmod(0o600);p.write_text('tampered');p.chmod(0o400)
        with self.assertRaisesRegex(m.MaterializerError,'digest mismatch'):
            m.verify_stage(stage,digest)
    def test_vetted_receipt_adapter_exact_edge_and_supplemental_path(self):
        supplementary=self.inputs/'upstream-LICENSE.txt';supplementary.write_text('reviewed synthetic notice\n')
        row={**self.a,'archive_path':'a.tgz','tarball_id':'a@1.0.0','package_manager_executed':False,'runtime_verified':False,'release_ready':False,
             'package_json_optional_dependencies':{},'package_json_peer_dependencies':{},'package_json_peer_dependencies_meta':{},
             'snapshot_dependencies':{'b':{'kind':'dependencies','snapshot':'b@1.0.0'},'peer':{'kind':'dependencies','snapshot':'peer@1.0.0'}},
             'license':{'spdx':'MIT','notices':[{'path':'LICENSE','bytes':self.a['license']['notices'][0]['size'],'sha256':self.a['license']['notices'][0]['sha256']}],
                        'supplemental_notices':[{'path':'upstream-LICENSE.txt','bytes':supplementary.stat().st_size,'sha256':sha(supplementary.read_bytes()),'source_url':'https://example.invalid/LICENSE'}]}}
        obj={'schema_version':1,'source_commit':'0'*40,'lock_sha256':'1'*64,'plan':'linux-x64-glibc/eager-server-platform-optional',
             'application_executed':False,'lifecycle_executed':False,'package_manager_executed':False,'dependency_closure_complete':False,'runtime_verified':False,'release_ready':False,'packages':[row],
             'verified_snapshot_count':1,'planned_snapshot_count':3,'missing_snapshots':['b@1.0.0','peer@1.0.0']}
        p=self.inputs/'review.json';p.write_text(json.dumps(obj))
        with self.assertRaisesRegex(m.MaterializerError,'source lock mismatch'):
            m.adapt_eager_receipt(p,sha(p.read_bytes()),self.lock,self.context,'2'*64)
        approved=m.adapt_eager_receipt(p,sha(p.read_bytes()),self.lock,self.context,'1'*64)
        result=m.materialize(self.context,approved,self.outputs/'out',source_info={'scope':'synthetic'})
        self.assertEqual(len(result['snapshots'][self.a['snapshot']]['supplemental_notice_files']),1)
        row['snapshot_dependencies']['peer']['snapshot']='peer@2.0.0';p.write_text(json.dumps(obj))
        with self.assertRaisesRegex(m.MaterializerError,'edge receipt differs'):
            m.adapt_eager_receipt(p,sha(p.read_bytes()),self.lock,self.context,'1'*64)
    def test_unreviewed_git_helper_never_executes(self):
        fake=self.root/'fake-repo';(fake/'scripts').mkdir(parents=True)
        sentinel=self.root/'ran'
        (fake/'scripts/tori_stage_node_compile.py').write_text('from pathlib import Path\nPath('+repr(str(sentinel))+').touch()\n')
        with self.assertRaisesRegex(m.MaterializerError,'unapproved Git verification helper'):
            m.exact_source(fake,'0'*40)
        self.assertFalse(sentinel.exists())

    def test_verified_helper_executes_checked_bytes_not_changed_file(self):
        from unittest.mock import patch
        helper=self.root/'checked.py';original=b'value=42\n';helper.write_bytes(original)
        sentinel=self.root/'ran'
        def mutating_read(path,limit):
            helper.write_text('from pathlib import Path\nPath('+repr(str(sentinel))+').touch()\n')
            return original
        with patch.object(m,'read_regular',side_effect=mutating_read):
            module,data=m.load_reviewed_helper(helper,sha(original))
        self.assertEqual(module.value,42)
        self.assertEqual(data,original)
        self.assertFalse(sentinel.exists())

    def test_unreviewed_yaml_tool_never_executes(self):
        fake=self.root/'yaml';fake.mkdir()
        marker=self.root/'yaml-ran'
        (fake/'__init__.py').write_text('from pathlib import Path\nPath('+repr(str(marker))+').touch()\n')
        with self.assertRaisesRegex(m.MaterializerError,'PyYAML tooling inventory mismatch'):
            m.parse_lock(b'lockfileVersion: 9.0\n',fake,'0'*64)
        self.assertFalse(marker.exists())
    def test_reviewed_mdx_is_text_not_executable(self):
        self.assertEqual(str(m.safe_path('docs/review.mdx')),'docs/review.mdx')
        with self.assertRaisesRegex(m.MaterializerError,'unapproved text path'):
            m.safe_path('docs/audio.mp3')

    def test_only_reviewed_truncated_documentation_uri_placeholder(self):
        # Literal PNG signature-prefix + ellipsis is a truncated documentation
        # placeholder, not a real encoded image. No actual media bytes staged.
        m.verify_no_embedded_media('data:image/png;base64,iVBOR...', 'ai','7.0.30','docs/04-ai-sdk-ui/50-stream-protocol.mdx')
        m.verify_no_embedded_media('data:image/png;base64,${example}', 'ai','7.0.30','README.md')
        for text,name,version,path in [
            ('data:image/png;base64,iVBORw0KGgo'+'A'*40,'ai','7.0.30','docs/04-ai-sdk-ui/02-chatbot.mdx'),
            ('data:image/png;base64,iVBOR...','other','1.0.0','README.md'),
            ('data:audio/mpeg;base64,'+'A'*40,'ai','7.0.30','README.md'),
        ]:
            with self.assertRaisesRegex(m.MaterializerError,'embedded media marker'):
                m.verify_no_embedded_media(text,name,version,path)
    def test_materialize_rejects_archive_root_output_before_archive_read(self):
        from unittest.mock import patch
        out=self.inputs/'nested-stage'
        before=self.a['archive_path'].read_bytes()
        with patch.object(m,'verify_archive',side_effect=AssertionError('archive read before overlap guard')):
            with self.assertRaisesRegex(m.MaterializerError,'output overlaps protected input'):
                m.materialize(self.context,[self.a],out)
        self.assertFalse(out.exists())
        self.assertEqual(before,self.a['archive_path'].read_bytes())

    def test_materialize_rejects_supplemental_notice_root_before_write(self):
        from unittest.mock import patch
        other=self.root/'other-reviewed';other.mkdir(mode=0o700)
        notice=other/'LICENSE.txt';notice.write_bytes(b'notice')
        row={**self.a,'supplemental_notice_inputs':[{'source_path':notice,'path':'LICENSE.txt','size':6,'sha256':sha(b'notice')}]}
        with patch.object(m,'verify_archive',side_effect=AssertionError('archive read before overlap guard')):
            with self.assertRaisesRegex(m.MaterializerError,'output overlaps protected input'):
                m.materialize(self.context,[row],other/'nested-stage')
        self.assertEqual(notice.read_bytes(),b'notice')
        self.assertFalse((other/'nested-stage').exists())

    def test_cli_rejects_repo_closure_and_compile_evidence_roots_before_tool_execution(self):
        from types import SimpleNamespace
        from unittest.mock import patch
        repo=self.root/'repo';repo.mkdir()
        proof=self.root/'compile-proof';proof.mkdir()
        closure_root=self.root/'closure-proof';closure_root.mkdir()
        closure=closure_root/'plan.json';closure.write_bytes(b'{}')
        yaml_root=self.root/'reviewed-yaml';yaml_root.mkdir()
        base=dict(repo=repo,closure=closure,compile_proof_dir=proof,pyyaml_root=yaml_root,
                  receipt=[],acp=None,commit='0'*40)
        for dst in (repo/'new',closure_root/'new',proof/'new',yaml_root/'new',repo,self.root):
            with patch.object(m,'exact_source',side_effect=AssertionError('tool execution before overlap guard')):
                with self.assertRaisesRegex(m.MaterializerError,'output overlaps protected input'):
                    m.main(SimpleNamespace(**base,out=dst))
        self.assertFalse((repo/'new').exists())
        self.assertFalse((proof/'new').exists())
        self.assertEqual(closure.read_bytes(),b'{}')

    def test_cli_rejects_receipt_root_and_explicit_archive_root(self):
        from types import SimpleNamespace
        from unittest.mock import patch
        repo=self.root/'repo';repo.mkdir()
        proof=self.root/'compile-proof';proof.mkdir()
        closure_root=self.root/'closure-proof';closure_root.mkdir()
        closure=closure_root/'plan.json';closure.write_bytes(b'{}')
        yaml_root=self.root/'reviewed-yaml';yaml_root.mkdir()
        receipt_root=self.root/'receipts';receipt_root.mkdir()
        receipt=receipt_root/'review.json';receipt.write_bytes(b'{}')
        archive_root=self.root/'archives';archive_root.mkdir()
        archive=archive_root/'package.tgz';archive.write_bytes(b'archive bytes')
        a=dict(repo=repo,closure=closure,compile_proof_dir=proof,pyyaml_root=yaml_root,commit='0'*40,
               receipt=[[str(receipt),sha(b'{}')]],acp=[str(receipt),sha(b'{}'),str(archive)])
        for dst in (receipt_root/'new',archive_root/'new'):
            with patch.object(m,'exact_source',side_effect=AssertionError('tool execution before overlap guard')):
                with self.assertRaisesRegex(m.MaterializerError,'output overlaps protected input'):
                    m.main(SimpleNamespace(**a,out=dst))
        self.assertEqual(archive.read_bytes(),b'archive bytes')
        self.assertFalse((archive_root/'new').exists())

    def test_cli_rejects_acp_approved_evidence_root_before_tool_execution(self):
        from types import SimpleNamespace
        from unittest.mock import patch
        repo=self.root/'repo';repo.mkdir()
        proof=self.root/'compile-proof';proof.mkdir()
        closure_root=self.root/'closure-proof';closure_root.mkdir()
        closure=closure_root/'plan.json';closure.write_bytes(b'{}')
        yaml_root=self.root/'reviewed-yaml';yaml_root.mkdir()
        receipt_root=self.root/'receipts';receipt_root.mkdir()
        evidence_root=self.root/'reviewed-evidence';evidence_root.mkdir()
        evidence=evidence_root/'license.txt';evidence.write_bytes(b'reviewed proof')
        receipt=receipt_root/'review.json'
        receipt.write_text(json.dumps({'evidence':[{'file':str(evidence)}]}))
        archive_root=self.root/'archives';archive_root.mkdir()
        archive=archive_root/'package.tgz';archive.write_bytes(b'archive bytes')
        a=dict(repo=repo,closure=closure,compile_proof_dir=proof,pyyaml_root=yaml_root,commit='0'*40,
               receipt=[],acp=[str(receipt),sha(receipt.read_bytes()),str(archive)],out=evidence_root/'new')
        with patch.object(m,'exact_source',side_effect=AssertionError('tool execution before overlap guard')):
            with self.assertRaisesRegex(m.MaterializerError,'output overlaps protected input'):
                m.main(SimpleNamespace(**a))
        self.assertFalse((evidence_root/'new').exists())
        self.assertEqual(evidence.read_bytes(),b'reviewed proof')

    def test_canonical_alias_and_symlink_refused(self):
        alias=self.root/'alias';alias.symlink_to(self.outputs,target_is_directory=True)
        for dst in (alias/'new',self.outputs/'subdir'/'..'/'new'):
            with self.assertRaisesRegex(m.MaterializerError,'canonical'):
                m.validate_stage_destination(dst,[self.inputs])
        bad=self.root/'input-alias';bad.symlink_to(self.inputs,target_is_directory=True)
        with self.assertRaisesRegex(m.MaterializerError,'canonical'):
            m.validate_stage_destination(self.outputs/'new',[bad])
    def test_undeclared_conditional_root_not_bound(self):
        context=m.validate_graph(self.lock,{'dependencies':{}},{'a':self.a['snapshot']},{'a':self.a['snapshot']},set(self.lock['snapshots']),allow_missing_importer=True)
        result=m.materialize(context,[self.a],self.outputs/'out',source_info={'scope':'synthetic'})
        self.assertEqual(result['root_bindings'],{})
        self.assertEqual(result['conditional_unbound_roots'],{'a':self.a['snapshot']})

if __name__=='__main__':unittest.main()
