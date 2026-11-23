import base64
import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import runpy
import sys
import tempfile
import unittest
from unittest.mock import patch

import prepare_artifact as prepare
import test_verify_producer as producer


def environment():
    return dict(GITHUB_REPOSITORY='sneat-co/amastage', GITHUB_EVENT_NAME='workflow_dispatch',
                GITHUB_REF='refs/heads/main', GITHUB_WORKFLOW_SHA='e' * 40,
                GITHUB_WORKFLOW_REF='sneat-co/amastage/' + prepare.WORKFLOW + '@refs/heads/main',
                GITHUB_RUN_ID='1000', GITHUB_RUN_ATTEMPT='1',
                INPUT_RUN_ID='123', INPUT_RUN_ATTEMPT='1', INPUT_ARTIFACT_ID='456',
                INPUT_PRODUCER_JOB_ID='789', INPUT_SOURCE_SHA='a' * 40, INPUT_SOURCE_TREE='b' * 40,
                INPUT_EXPECTED_WORKER_SHA256='0' * 64, INPUT_EXPECTED_CONFIG_SHA256='0' * 64)


class Fixture(producer.Fixture):
    def __init__(self):
        super().__init__()
        self.data[''].update(private=True, default_branch='main')
        self.data['/actions/runs/123'].update(head_sha='a' * 40, head_branch='main', event='push')
        self.data[producer.JOBS]['jobs'][0]['head_sha'] = 'a' * 40
        self.data['/actions/artifacts/456']['workflow_run'].update(head_sha='a' * 40, head_branch='main')
        self.files = dict(zip(prepare.RUNTIME, [b'export default {};',
                          b'{"assets":{"directory":"../../dist/amastage-app-staged/browser"}}']))
        self.expected = {name: prepare.stager.digest(content) for name, content in self.files.items()}
        self.tree_path = '/git/trees/' + 'b' * 40 + '?recursive=1'
        self.tree = dict(sha='b' * 40, truncated=False, tree=[])
        self.data[self.tree_path] = self.tree
        for name, content in self.files.items():
            sha = hashlib.sha1(b'blob ' + str(len(content)).encode() + b'\0' + content).hexdigest()
            self.tree['tree'].append(dict(path=name, mode='100644', type='blob', sha=sha))
            self.data['/git/blobs/' + sha] = dict(sha=sha, encoding='base64', size=len(content),
                                               content=base64.b64encode(content).decode() + '\n')
        self.selectors, _ = prepare.inputs(environment())
        self.context = {'repository': 'sneat-co/amastage', 'sha': 'e' * 40}

    def prepare(self, destination):
        return prepare.prepare(self.api(), self.selectors, self.expected, self.context, destination)


class PreparationTests(unittest.TestCase):
    def test_real_verifier_stager_and_inert_files_compose(self):
        fixture = Fixture()
        with tempfile.TemporaryDirectory() as parent:
            destination = Path(parent).resolve() / 'bundle'
            receipt = fixture.prepare(destination)
            self.assertFalse(receipt['deployment_authorized'])
            self.assertFalse(receipt['human_review_authorized'])
            self.assertEqual(receipt['source_sha'], 'a' * 40)
            self.assertEqual(set(receipt), {'schema_version', 'trusted_workflow', 'policy', 'source_sha',
                                          'source_tree', 'runtime_files', 'deployment_authorized',
                                          'human_review_authorized', 'evidence_sha256'})
            for name, content in fixture.files.items():
                self.assertEqual((destination / name).read_bytes(), content)
                self.assertEqual((destination / name).stat().st_mode & 0o777, 0o644)
                self.assertEqual(receipt['runtime_files'][name]['sha256'], fixture.expected[name])
            browser = destination / 'dist/amastage-app-staged/browser'
            self.assertEqual((browser / 'assets/main.js').read_bytes(), b'original bytes')
            config = destination / prepare.RUNTIME[1]
            relative = json.loads(config.read_text())['assets']['directory']
            self.assertEqual((config.parent / relative).resolve(), browser)
            self.assertFalse((browser / 'receipt.json').exists())
            for name, digest in receipt['evidence_sha256'].items():
                self.assertEqual(prepare.stager.digest((destination / name).read_bytes()), digest)
            for name in ['preparation.json', 'original/selection.json', 'original/verification.json']:
                text = (destination / 'provenance' / name).read_text()
                for secret in [producer.TOKEN, producer.STORAGE, 'private-person', 'private@example.invalid']:
                    self.assertNotIn(secret, text)
            calls = [url for url, _, _ in fixture.calls]
            self.assertLess(calls.index(producer.STORAGE), next(i for i, url in enumerate(calls) if '/git/trees/' in url))
            self.assertEqual(list(Path(parent).iterdir()), [destination])

    def assert_clean_failure(self, fixture, error=Exception):
        with tempfile.TemporaryDirectory() as parent:
            with self.assertRaises(error):
                fixture.prepare(Path(parent).resolve() / 'bundle')
            self.assertEqual(list(Path(parent).iterdir()), [])

    def test_no_selected_source_reads_before_verification_and_staging(self):
        for stage in ('verify', 'stage'):
            fixture = Fixture()
            module, name = ((prepare.verifier, 'verify_to_directory') if stage == 'verify'
                            else (prepare.stager, 'stage'))
            with patch.object(module, name, side_effect=ValueError('private error')):
                self.assert_clean_failure(fixture)
            self.assertFalse(any('/git/trees/' in url or '/git/blobs/' in url for url, _, _ in fixture.calls))
        fixture = Fixture()
        fixture.data['/actions/artifacts/456']['digest'] = 'sha256:' + '0' * 64
        self.assert_clean_failure(fixture)
        self.assertFalse(any('/git/trees/' in url for url, _, _ in fixture.calls))

    def test_repository_tree_and_file_rejections(self):
        mutations = [
            lambda f: f.data[''].update(private=False),
            lambda f: f.data[''].update(default_branch='other'),
            lambda f: f.data[''].update(full_name='foreign/repo'),
            lambda f: f.tree.update(truncated=True),
            lambda f: f.tree.update(sha='c' * 40),
            lambda f: f.tree.update(tree={}),
            lambda f: f.tree['tree'].pop(),
            lambda f: f.tree['tree'].append(f.tree['tree'][0].copy()),
            lambda f: f.tree['tree'][0].update(mode='120000'),
            lambda f: f.tree['tree'][0].update(type='tree'),
            lambda f: f.tree['tree'][0].update(sha='../../untrusted'),
            lambda f: f.expected.update({prepare.RUNTIME[0]: '0' * 64}),
        ]
        for mutate in mutations:
            with self.subTest(mutate=mutate):
                fixture = Fixture()
                mutate(fixture)
                self.assert_clean_failure(fixture)
        for change in [dict(sha='c' * 40), dict(encoding='other'), dict(size=0), dict(size=True),
                       dict(size=prepare.MAX_BLOB + 1), dict(content=[]), dict(content='A' * (2 * prepare.MAX_BLOB + 1)),
                       dict(content='!'), dict(size=1), dict(content=base64.b64encode(b'X' * 18).decode())]:
            with self.subTest(change=change):
                fixture = Fixture()
                fixture.data['/git/blobs/' + fixture.tree['tree'][0]['sha']].update(change)
                self.assert_clean_failure(fixture)

    def test_private_parent_collision_and_atomic_cleanup(self):
        fixture = Fixture()
        with tempfile.TemporaryDirectory() as parent:
            parent = Path(parent).resolve()
            destination = parent / 'bundle'
            parent.chmod(0o755)
            with self.assertRaisesRegex(prepare.verifier.Rejected, 'private'):
                fixture.prepare(destination)
            parent.chmod(0o700)
            destination.mkdir()
            with self.assertRaisesRegex(prepare.verifier.Rejected, 'already-exists'):
                fixture.prepare(destination)
            self.assertTrue(destination.is_dir())
            destination.rmdir()
            destination.symlink_to(parent / 'absent')
            with self.assertRaisesRegex(prepare.verifier.Rejected, 'already-exists'):
                fixture.prepare(destination)
            destination.unlink()
            original = os.rename
            def fail_final(source, target):
                if Path(target) == destination:
                    raise OSError('private path')
                return original(source, target)
            with patch.object(prepare.os, 'rename', side_effect=fail_final):
                with self.assertRaises(OSError):
                    fixture.prepare(destination)
            self.assertEqual(list(parent.iterdir()), [])
        with patch.object(prepare.Path, 'write_text', side_effect=KeyboardInterrupt):
            self.assert_clean_failure(Fixture(), KeyboardInterrupt)

    def test_trusted_checkout_tools_and_context(self):
        with tempfile.TemporaryDirectory() as parent:
            root = Path(parent).resolve()
            prepare.git(root, 'init', '-q')
            for name in prepare.TOOLS + (prepare.DEPLOY,):
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text('fixed trusted bytes\n')
            prepare.git(root, 'add', '.')
            prepare.git(root, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid',
                        'commit', '-qm', 'fixture')
            env = environment()
            env['GITHUB_WORKFLOW_SHA'] = prepare.git(root, 'rev-parse', 'HEAD').decode().strip()
            result = prepare.trusted_context(env, root)
            self.assertEqual(result['sha'], env['GITHUB_WORKFLOW_SHA'])
            self.assertEqual(result['tree'], prepare.git(root, 'rev-parse', 'HEAD^{tree}').decode().strip())
            self.assertEqual(set(result['files']), set(prepare.TOOLS))
            self.assertEqual(result['workflow'], prepare.WORKFLOW)
            deploy_ref = 'sneat-co/amastage/' + prepare.DEPLOY + '@refs/heads/main'
            for event in ('workflow_run', 'workflow_dispatch'):
                with self.subTest(event=event):
                    called = prepare.trusted_context(
                        dict(env, GITHUB_EVENT_NAME=event, GITHUB_WORKFLOW_REF=deploy_ref), root)
                    self.assertEqual(called['workflow'], prepare.DEPLOY)
                    self.assertEqual(set(called['files']), set(prepare.TOOLS + (prepare.DEPLOY,)))
            for event, ref in [('workflow_run', env['GITHUB_WORKFLOW_REF']), ('push', deploy_ref),
                               ('workflow_run', deploy_ref.replace('main', 'feature'))]:
                with self.subTest(event=event, ref=ref), self.assertRaises(prepare.verifier.Rejected):
                    prepare.trusted_context(dict(env, GITHUB_EVENT_NAME=event, GITHUB_WORKFLOW_REF=ref), root)
            for key, value in [('GITHUB_REPOSITORY', 'foreign/repo'), ('GITHUB_EVENT_NAME', 'push'),
                               ('GITHUB_REF', 'refs/heads/feature'), ('GITHUB_WORKFLOW_REF', 'wrong'),
                               ('GITHUB_WORKFLOW_SHA', 'bad'), ('GITHUB_WORKFLOW_SHA', 'e' * 40),
                               ('GITHUB_RUN_ID', '0'), ('GITHUB_RUN_ATTEMPT', '1; command')]:
                with self.subTest(key=key), self.assertRaises(prepare.verifier.Rejected):
                    prepare.trusted_context(dict(env, **{key: value}), root)
            path = root / prepare.TOOLS[0]
            path.write_text('modified')
            with self.assertRaisesRegex(prepare.verifier.Rejected, 'modified'):
                prepare.trusted_context(env, root)
            path.unlink()
            path.symlink_to(root / prepare.TOOLS[1])
            with self.assertRaisesRegex(prepare.verifier.Rejected, 'tool-path'):
                prepare.trusted_context(env, root)

    def test_selectors_and_cli_do_not_leak_errors(self):
        env = environment()
        for key, value in [('INPUT_RUN_ID', '1; arbitrary command'), ('INPUT_RUN_ATTEMPT', '0'),
                           ('INPUT_SOURCE_SHA', '../invalid'), ('INPUT_EXPECTED_CONFIG_SHA256', 'bad')]:
            with self.subTest(key=key), self.assertRaises(prepare.verifier.Rejected):
                prepare.inputs(dict(env, **{key: value}))
        for error, expected in [(None, 0), (ValueError('token/private/path'), 1),
                                (prepare.verifier.Rejected('runtime-digest-mismatch'), 1),
                                (KeyboardInterrupt(), 130)]:
            with patch.object(prepare, 'trusted_context', return_value={}), \
                    patch.object(prepare, 'inputs', return_value=({}, {})), \
                    patch.object(prepare.verifier, 'GitHub'), \
                    patch.object(prepare, 'prepare', side_effect=error) as called, \
                    patch.dict(os.environ, PREPARATION_OUTPUT='/unused'), \
                    contextlib.redirect_stderr(io.StringIO()) as stderr:
                self.assertEqual(prepare.main(), expected)
                self.assertNotIn('token/private/path', stderr.getvalue())
                called.assert_called_once()
        with patch.dict(os.environ, {}, clear=True), contextlib.redirect_stderr(io.StringIO()), \
                self.assertRaises(SystemExit) as caught:
            runpy.run_path(str(Path(prepare.__file__)), run_name='__main__')
        self.assertEqual(caught.exception.code, 1)


if __name__ == '__main__':
    unittest.main()
