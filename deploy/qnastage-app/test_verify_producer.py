import contextlib
import io
import json
from pathlib import Path
import runpy
import sys
import tempfile
import unittest
from unittest.mock import patch
import urllib.error

import stage_artifact as stager
import test_stage_artifact as fixtures
import verify_producer as verifier

TOKEN = 'private-fixture-token'
STORAGE = 'https://productionresultssa8.blob.core.windows.net/package.zip?sig=private-signature'
JOBS = '/actions/runs/123/attempts/1/jobs?per_page=100&page=1'


def selectors():
    return dict(run_id=123, run_attempt=1, artifact_id=456, producer_job_id=789,
                reviewed_sha='c' * 40, reviewed_tree='b' * 40,
                source_sha='a' * 40, source_tree='b' * 40,
                policy='rehearsal-pr', pr_number=75, base_sha='d' * 40)


class Response(io.BytesIO):
    def __init__(self, body=b'', status=200, headers=None):
        super().__init__(body)
        self.status = status
        self.headers = {} if headers is None else headers


class Fixture:
    """Sanitized API-shaped fixtures; never perform a real request."""
    def __init__(self):
        self.archive, selection = fixtures.package()
        self.calls = []
        repository = {'id': 99, 'full_name': verifier.REPOSITORY}
        self.data = {
            '': repository,
            '/actions/workflows/ci.yml': {'id': 100, 'path': verifier.WORKFLOW},
            '/actions/runs/123': {
                'id': 123, 'workflow_id': 100, 'run_attempt': 1,
                'status': 'completed', 'conclusion': 'success',
                'path': verifier.WORKFLOW + '@refs/pull/75/merge',
                'repository': repository, 'head_repository': repository,
                'head_sha': 'c' * 40, 'head_branch': 'feature', 'event': 'pull_request',
                'pull_requests': [{'number': 75}],
                'run_started_at': '2026-11-17T10:00:00Z', 'updated_at': '2026-11-17T10:05:00Z',
                'actor': {'name': 'private-person', 'email': 'private@example.invalid'},
            },
            JOBS: {'total_count': 1, 'jobs': [{
                'id': 789, 'run_id': 123, 'name': verifier.JOB, 'head_sha': 'c' * 40,
                'status': 'completed', 'conclusion': 'success',
                'started_at': '2026-11-17T10:01:00Z', 'completed_at': '2026-11-17T10:04:00Z',
                # No run_attempt: membership comes from the selected API endpoint.
            }]},
            '/pulls/75': {'number': 75, 'head': {'sha': 'c' * 40, 'repo': repository},
                          'base': {'sha': 'd' * 40, 'repo': repository}},
            '/git/commits/' + 'c' * 40: {'sha': 'c' * 40, 'tree': {'sha': 'b' * 40}, 'parents': []},
            '/git/commits/' + 'a' * 40: {
                'sha': 'a' * 40, 'tree': {'sha': 'b' * 40},
                'parents': [{'sha': 'd' * 40}, {'sha': 'c' * 40}],
                'author': {'name': 'private-person', 'email': 'private@example.invalid'},
            },
            '/actions/artifacts/456': {
                'id': 456, 'name': verifier.ARTIFACT, 'expired': False,
                'size_in_bytes': len(self.archive), 'digest': 'sha256:' + selection['archive_sha256'],
                'created_at': '2026-11-17T10:03:00Z',
                'archive_download_url': 'https://untrusted.invalid/never-follow',
                'workflow_run': {'id': 123, 'repository_id': 99, 'head_repository_id': 99,
                                 'head_sha': 'c' * 40, 'head_branch': 'feature'},
            },
        }

    def open(self, url, headers, timeout):
        self.calls.append((url, headers.copy(), timeout))
        if url == STORAGE:
            return Response(self.archive, headers={'Content-Length': str(len(self.archive))})
        if url == verifier.API + verifier.PREFIX + '/actions/artifacts/456/zip':
            return Response(status=302, headers={'Location': STORAGE})
        suffix = url.removeprefix(verifier.API + verifier.PREFIX)
        if suffix not in self.data:
            raise AssertionError('unexpected fixture request')
        return Response(json.dumps(self.data[suffix]).encode())

    def api(self):
        return verifier.GitHub(TOKEN, opener=self.open)


class IdentityTests(unittest.TestCase):
    def rejects_without_output(self, fixture, selected=None, error=Exception):
        with tempfile.TemporaryDirectory() as parent:
            parent = Path(parent).resolve()
            destination = Path(parent) / 'accepted'
            with self.assertRaises(error):
                verifier.verify_to_directory(fixture.api(), selected or selectors(), destination)
            self.assertEqual(list(Path(parent).iterdir()), [])

    def test_verified_archive_closed_selection_and_unchanged_stager(self):
        fixture = Fixture()
        with tempfile.TemporaryDirectory() as parent:
            parent = Path(parent).resolve()
            destination = Path(parent) / 'verified'
            selected = selectors()
            selected['Authorization'] = TOKEN
            verifier.verify_to_directory(fixture.api(), selected, destination)
            self.assertEqual({p.name for p in destination.iterdir()},
                             {'archive.zip', 'selection.json', 'verification.json'})
            selection = json.loads((destination / 'selection.json').read_text())
            self.assertEqual(set(selection), set(fixtures.selection()))
            stager.stage(destination / 'archive.zip', selection, Path(parent) / 'staged')
            self.assertIn('not-attestation', (destination / 'verification.json').read_text())
            persisted = (destination / 'selection.json').read_text() + (destination / 'verification.json').read_text()
            for forbidden in [TOKEN, 'private-person', 'private@example.invalid', STORAGE, 'Authorization']:
                self.assertNotIn(forbidden, persisted)
        for url, headers, timeout in fixture.calls:
            self.assertLessEqual(timeout, 10)
            if url == STORAGE:
                self.assertNotIn('Authorization', headers)
            else:
                self.assertTrue(url.startswith(verifier.API + verifier.PREFIX))
                self.assertEqual(headers['Authorization'], 'Bearer ' + TOKEN)
        self.assertEqual(sum(url.endswith('/actions/runs/123') for url, _, _ in fixture.calls), 2)

    def test_each_producer_identity_mismatch_fails_without_output(self):
        cases = [
            ('', 'full_name', 'fork/qnastage'),
            ('/actions/workflows/ci.yml', 'path', 'other.yml'),
            ('/actions/runs/123', 'workflow_id', 101),
            ('/actions/runs/123', 'run_attempt', 2),
            ('/actions/runs/123', 'conclusion', 'failure'),
            ('/actions/runs/123', 'event', 'workflow_dispatch'),
            ('/actions/runs/123', 'path', '.github/workflows/evil.yml@main'),
            ('/actions/runs/123', 'head_sha', 'e' * 40),
            ('/actions/runs/123', 'head_repository', {'id': 98, 'full_name': 'fork/qnastage'}),
            ('/actions/runs/123', 'pull_requests', [{'number': 76}]),
            ('/actions/artifacts/456', 'id', 457),
            ('/actions/artifacts/456', 'name', 'other'),
            ('/actions/artifacts/456', 'expired', True),
            ('/actions/artifacts/456', 'digest', None),
            ('/actions/artifacts/456', 'digest', 'sha256:' + '0' * 64),
            ('/actions/artifacts/456', 'size_in_bytes', stager.MAX_ARCHIVE + 1),
            ('/actions/artifacts/456', 'created_at', '2026-11-17T10:00:30Z'),
            ('/actions/artifacts/456', 'created_at', '2026-11-17T10:04:30Z'),
            ('/git/commits/' + 'a' * 40, 'tree', {'sha': 'e' * 40}),
            ('/git/commits/' + 'c' * 40, 'tree', {'sha': 'e' * 40}),
            ('/git/commits/' + 'a' * 40, 'parents', [{'sha': 'c' * 40}, {'sha': 'd' * 40}]),
        ]
        for endpoint, field, value in cases:
            with self.subTest(endpoint=endpoint, field=field, value=value):
                fixture = Fixture()
                fixture.data[endpoint][field] = value
                self.rejects_without_output(fixture, error=verifier.Rejected)

    def test_job_membership_identity_and_window(self):
        for field, value in [('id', 790), ('run_id', 124), ('name', 'backend / Build & test'),
                             ('head_sha', 'e' * 40), ('conclusion', 'failure'),
                             ('started_at', '2026-11-17T09:59:00Z')]:
            with self.subTest(field=field):
                fixture = Fixture()
                fixture.data[JOBS]['jobs'][0][field] = value
                self.rejects_without_output(fixture)
        for field in ['id', 'repository_id', 'head_repository_id', 'head_sha', 'head_branch']:
            fixture = Fixture()
            fixture.data['/actions/artifacts/456']['workflow_run'][field] = 'wrong'
            self.rejects_without_output(fixture)
        for side in ['head', 'base']:
            for field, value in [('sha', 'e' * 40), ('repo', {'id': 98, 'full_name': 'fork/qnastage'})]:
                fixture = Fixture()
                fixture.data['/pulls/75'][side][field] = value
                self.rejects_without_output(fixture)

    def test_attempt_jobs_bounded_complete_pagination(self):
        fixture = Fixture()
        job = fixture.data[JOBS]['jobs'][0]
        fixture.data[JOBS] = {'total_count': 101, 'jobs': [dict(job, id=i) for i in range(100)]}
        fixture.data[JOBS[:-1] + '2'] = {'total_count': 101, 'jobs': [job]}
        verifier.verified_selection(fixture.api(), selectors())
        for count, jobs in [(301, [job]), (2, [job]), (2, [job, job])]:
            fixture = Fixture()
            fixture.data[JOBS] = {'total_count': count, 'jobs': jobs}
            self.rejects_without_output(fixture)

    def test_current_attempt_rechecked_after_download(self):
        fixture = Fixture()
        original = fixture.open

        def open_changed(url, headers, timeout):
            response = original(url, headers, timeout)
            if url == STORAGE:
                fixture.data['/actions/runs/123']['run_attempt'] = 2
            return response

        fixture.open = open_changed
        self.rejects_without_output(fixture, error=verifier.Rejected)

    def test_push_main_policy_requires_direct_source(self):
        fixture, selected = Fixture(), selectors()
        selected.update(policy='main-push', pr_number=None, base_sha=None, reviewed_sha='a' * 40)
        run = fixture.data['/actions/runs/123']
        run.update(event='push', head_branch='main', head_sha='a' * 40, path=verifier.WORKFLOW + '@main')
        fixture.data[JOBS]['jobs'][0]['head_sha'] = 'a' * 40
        fixture.data['/actions/artifacts/456']['workflow_run'].update(head_branch='main', head_sha='a' * 40)
        _, _, receipt = verifier.verified_selection(fixture.api(), selected)
        self.assertEqual(receipt['policy'], 'main-push')
        self.assertIs(receipt['deployment_authorized'], False)
        run['head_branch'] = 'feature'
        self.rejects_without_output(fixture, selected)

    def test_invalid_or_wrong_base_package_never_publishes(self):
        for content in [b'bad zip', fixtures.package(fixtures.tar_bytes([
                fixtures.entry(stager.BROWSER + 'index.html', b'<base href="/">')]))[0]]:
            fixture = Fixture()
            fixture.archive = content
            fixture.data['/actions/artifacts/456'].update(size_in_bytes=len(content), digest='sha256:' + stager.digest(content))
            self.rejects_without_output(fixture)

    def test_publication_failure_discards_temporary_and_final_directory(self):
        for target in ['verify_producer.os.rename', 'verify_producer.Path.write_bytes', 'verify_producer.Path.write_text']:
            with self.subTest(target=target), patch(target, side_effect=OSError('private URL')):
                self.rejects_without_output(Fixture())

    def test_interrupted_download_discards_all_output(self):
        fixture = Fixture()
        original = fixture.open

        def interrupted(url, headers, timeout):
            response = original(url, headers, timeout)
            if url == STORAGE:
                response.read1 = unittest.mock.Mock(side_effect=[b'partial', TimeoutError(STORAGE)])
            return response

        fixture.open = interrupted
        self.rejects_without_output(fixture)

    def test_existing_or_nonprivate_output_refused_before_network(self):
        fixture = Fixture()
        with tempfile.TemporaryDirectory() as parent:
            parent = Path(parent).resolve()
            destination = Path(parent) / 'existing'
            destination.mkdir()
            with self.assertRaises(verifier.Rejected):
                verifier.verify_to_directory(fixture.api(), selectors(), destination)
            Path(parent).chmod(0o755)
            with self.assertRaises(verifier.Rejected):
                verifier.verify_to_directory(fixture.api(), selectors(), Path(parent) / 'new')
            Path(parent).chmod(0o700)
            self.assertEqual(fixture.calls, [])


class TransportTests(unittest.TestCase):
    def test_unapproved_redirect_targets_never_receive_any_request(self):
        for target in ['http://productionresultssa8.blob.core.windows.net/a',
                       'https://evil.invalid/a', 'https://productionresultssa8.blob.core.windows.net.evil.invalid/a',
                       'https://u@productionresultssa8.blob.core.windows.net/a',
                       'https://productionresultssa8.blob.core.windows.net:443/a',
                       STORAGE + '#fragment', STORAGE + '\nheader']:
            calls = []
            def opener(url, headers, timeout):
                calls.append(url)
                return Response(status=302, headers={'Location': target})
            with self.subTest(target=target), self.assertRaises(verifier.Rejected):
                verifier.GitHub(TOKEN, opener=opener).archive(456)
            self.assertEqual(len(calls), 1)

    def test_second_redirect_is_not_followed_or_authenticated(self):
        calls = []
        def opener(url, headers, timeout):
            calls.append((url, headers))
            return Response(status=302, headers={'Location': STORAGE})
        with self.assertRaises(verifier.Rejected):
            verifier.GitHub(TOKEN, opener=opener).archive(456)
        self.assertEqual(len(calls), 2)
        self.assertNotIn('Authorization', calls[1][1])

    def test_response_limits_deadlines_and_metadata_errors(self):
        api = verifier.GitHub(TOKEN, opener=lambda *args: None)
        for response in [Response(b'012345', headers={'Content-Length': '6'}), Response(b'012345'),
                         Response(b'0', headers={'Content-Length': '4'})]:
            with self.assertRaises(verifier.Rejected):
                api.read(response, 5)
        for response in [Response(b'private-error', status=403), Response(b'[]'),
                         Response(b'{"id":1,"id":2}'), Response(b'broken')]:
            with self.assertRaises(Exception):
                verifier.GitHub(TOKEN, opener=lambda *args: response).metadata('/actions/runs/123')
        ticks = iter([0, 91])
        with self.assertRaisesRegex(verifier.Rejected, 'request-deadline'):
            verifier.GitHub(TOKEN, clock=lambda: next(ticks)).remaining()

    def test_real_opener_disables_redirects_and_proxies(self):
        with patch('verify_producer.urllib.request.build_opener') as build:
            build.return_value.open.return_value = Response()
            verifier.open_response(verifier.API + verifier.PREFIX, {}, 3)
            handlers = build.call_args.args
            self.assertEqual(handlers[0].proxies, {})
            self.assertIsInstance(handlers[1], verifier.NoRedirect)
            self.assertIsNone(handlers[1].redirect_request(None, None, 302, '', {}, STORAGE))
            error = urllib.error.HTTPError(STORAGE, 403, TOKEN, {}, None)
            build.return_value.open.side_effect = error
            self.assertIs(verifier.open_response(verifier.API + verifier.PREFIX, {}, 3), error)

    def test_slow_body_progress_rechecks_deadline_without_buffered_read(self):
        now = [0]
        api = verifier.GitHub(TOKEN, clock=lambda: now[0])
        response = Response()

        def progress(size):
            self.assertLessEqual(size, 65536)
            now[0] += 91
            return b'x'

        response.read = unittest.mock.Mock(side_effect=AssertionError('buffered read must not be used'))
        response.read1 = unittest.mock.Mock(side_effect=progress)
        with self.assertRaisesRegex(verifier.Rejected, 'request-deadline'):
            api.read(response, 65536)
        self.assertEqual(response.read1.call_count, 1)
        response.read.assert_not_called()

    def test_cli_errors_never_echo_token_url_or_traceback(self):
        args = ['--run-id', '123', '--run-attempt', '1', '--artifact-id', '456',
                '--producer-job-id', '789', '--reviewed-sha', 'c' * 40, '--reviewed-tree', 'b' * 40,
                '--source-sha', 'a' * 40, '--source-tree', 'b' * 40, '--policy', 'rehearsal-pr',
                '--pr-number', '75', '--base-sha', 'd' * 40, '--output', '/private/not-created']
        for error in [TimeoutError(STORAGE + TOKEN), ValueError(STORAGE + TOKEN), OSError(STORAGE + TOKEN)]:
            output = io.StringIO()
            with patch('verify_producer.GitHub', side_effect=error), contextlib.redirect_stderr(output):
                self.assertEqual(verifier.main(args), 1)
            self.assertNotIn(STORAGE, output.getvalue())
            self.assertNotIn(TOKEN, output.getvalue())
            self.assertNotIn('Traceback', output.getvalue())
        output = io.StringIO()
        with contextlib.redirect_stderr(output):
            self.assertEqual(verifier.main(['--unknown', TOKEN]), 1)
        self.assertNotIn(TOKEN, output.getvalue())

    def test_cli_success_interrupt_and_postpublication_stdout_failure(self):
        for stdout_failure in [False, True]:
            with self.subTest(stdout_failure=stdout_failure), tempfile.TemporaryDirectory() as parent:
                destination = Path(parent).resolve() / 'accepted'
                selected = selectors()
                selected['output'] = str(destination)
                args = [item for key, value in selected.items()
                        for item in ['--' + key.replace('_', '-'), str(value)]]
                output, errors = io.StringIO(), io.StringIO()
                if stdout_failure:
                    output.write = unittest.mock.Mock(side_effect=BrokenPipeError(STORAGE))
                with patch('verify_producer.GitHub', return_value=Fixture().api()), \
                        contextlib.redirect_stdout(output), contextlib.redirect_stderr(errors):
                    self.assertEqual(verifier.main(args), 1 if stdout_failure else 0)
                # Output is already complete when a final stdout write fails.
                self.assertEqual({p.name for p in destination.iterdir()},
                                 {'archive.zip', 'selection.json', 'verification.json'})
                self.assertNotIn('no accepted output', errors.getvalue())
                self.assertNotIn(STORAGE, errors.getvalue())
        errors = io.StringIO()
        with patch('verify_producer.GitHub', side_effect=KeyboardInterrupt), contextlib.redirect_stderr(errors):
            self.assertEqual(verifier.main(args), 130)
        self.assertIn('interrupted', errors.getvalue())

    def test_cli_entry_rejects_missing_arguments_without_network(self):
        with patch.object(sys, 'argv', ['verify_producer.py']), \
                contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as result:
            runpy.run_path(str(Path(verifier.__file__)), run_name='__main__')
        self.assertEqual(result.exception.code, 1)


if __name__ == '__main__':
    unittest.main()
