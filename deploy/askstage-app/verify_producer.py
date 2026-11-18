"""Authenticate an explicitly selected GitHub build; never deploy or rerun CI."""
import argparse
from datetime import datetime
import io
import json
import os
from pathlib import Path
import re
import shutil
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile

import stage_artifact as stager

REPOSITORY = 'sneat-co/askstage'
WORKFLOW = '.github/workflows/ci.yml'
ARTIFACT = 'askstage-app-production'
JOB = 'frontend lint · test · build / lint · test · build'
API = 'https://api.github.com'
PREFIX = '/repos/' + REPOSITORY
MAX_METADATA = 1024 * 1024


class Rejected(Exception):
    """Only fixed, non-sensitive error codes may reach the CLI."""


def require(condition, code):
    if not condition:
        raise Rejected(code)


def positive(value):
    return type(value) is int and value > 0


def timestamp(value):
    require(isinstance(value, str) and value.endswith('Z'), 'invalid-api-time')
    return datetime.fromisoformat(value[:-1] + '+00:00')


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def open_response(url, headers, timeout):
    # No ambient proxy, cookies, auth handler, or automatic redirect forwarding.
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    request = urllib.request.Request(url, headers=headers, method='GET')
    try:
        return opener.open(request, timeout=timeout)
    except urllib.error.HTTPError as response:
        return response  # Status only; never log/read an error body.


class GitHub:
    def __init__(self, token, opener=open_response, clock=time.monotonic):
        require(isinstance(token, str) and token and
                not any(ord(c) < 33 or ord(c) > 126 for c in token), 'missing-or-invalid-token')
        self.token, self.opener, self.clock = token, opener, clock
        self.deadline = clock() + 90

    def remaining(self):
        remaining = self.deadline - self.clock()
        require(remaining > 0, 'request-deadline')
        return min(10, remaining)

    def open(self, url, authenticated):
        headers = {'Accept': 'application/vnd.github+json',
                   'Accept-Encoding': 'identity', 'User-Agent': 'askstage-producer-verifier',
                   'X-GitHub-Api-Version': '2022-11-28'}
        if authenticated:
            require(url == API + PREFIX or url.startswith(API + PREFIX + '/'), 'invalid-api-target')
            headers['Authorization'] = 'Bearer ' + self.token
        return self.opener(url, headers, self.remaining())

    def read(self, response, limit):
        declared = response.headers.get('Content-Length')
        if declared is not None:
            require(re.fullmatch(r'[0-9]+', declared) and int(declared) <= limit, 'response-too-large')
        chunks, size = [], 0
        while True:
            self.remaining()
            # read() may buffer many socket reads while a peer slowly trickles
            # data. read1() returns available body progress for deadline checks.
            chunk = response.read1(min(65536, limit + 1 - size))
            if not chunk:
                break
            size += len(chunk)
            require(size <= limit, 'response-too-large')
            chunks.append(chunk)
        self.remaining()
        require(declared is None or size == int(declared), 'response-size-mismatch')
        return b''.join(chunks)

    def metadata(self, suffix):
        with self.open(API + PREFIX + suffix, True) as response:
            require(response.status == 200, 'github-metadata-unavailable')
            data = json.loads(self.read(response, MAX_METADATA), object_pairs_hook=stager.unique_object)
        require(isinstance(data, dict), 'invalid-api-object')
        return data

    def archive(self, artifact_id):
        # Never use archive_download_url (or any other URL) from metadata.
        with self.open(f'{API}{PREFIX}/actions/artifacts/{artifact_id}/zip', True) as response:
            require(response.status == 302, 'github-archive-redirect-required')
            location = response.headers.get('Location', '')
        require(isinstance(location, str) and len(location) <= 8192 and
                not any(ord(c) < 33 or ord(c) > 126 for c in location), 'invalid-storage-redirect')
        url = urllib.parse.urlsplit(location)
        require(url.scheme == 'https' and url.username is None and url.password is None and
                url.port is None and not url.fragment and url.path.startswith('/') and
                re.fullmatch(r'productionresultssa[0-9]+\.blob\.core\.windows\.net', url.hostname or ''),
                'unapproved-storage-host')
        # One vetted storage hop only; explicitly no Authorization on this call.
        with self.open(location, False) as response:
            require(response.status == 200, 'storage-download-unavailable')
            return self.read(response, stager.MAX_ARCHIVE)


def validate_selectors(s):
    for key in ('run_id', 'run_attempt', 'artifact_id', 'producer_job_id'):
        require(positive(s[key]), 'invalid-selector')
    for key in ('reviewed_sha', 'reviewed_tree', 'source_sha', 'source_tree'):
        require(isinstance(s[key], str) and re.fullmatch('[0-9a-f]{40}', s[key]), 'invalid-selector')
    require(s['source_tree'] == s['reviewed_tree'], 'selected-tree-mismatch')
    require(s['policy'] in ('rehearsal-pr', 'main-push'), 'invalid-policy')
    if s['policy'] == 'rehearsal-pr':
        require(positive(s.get('pr_number')) and isinstance(s.get('base_sha'), str) and
                re.fullmatch('[0-9a-f]{40}', s['base_sha']), 'pr-selectors-required')
    else:
        require(s.get('pr_number') is None and s.get('base_sha') is None, 'unexpected-pr-selectors')


def validate_run(run, s, repo_id, workflow_id):
    require(run['id'] == s['run_id'] and run['workflow_id'] == workflow_id, 'run-workflow-mismatch')
    require(run['run_attempt'] == s['run_attempt'], 'older-attempt-select-current-explicitly')
    require(run['status'] == 'completed' and run['conclusion'] == 'success', 'run-not-successful')
    # API run.path may include @ref; workflow ID + bare path identify the workflow.
    path, _, ref = run['path'].partition('@')
    require(path == WORKFLOW and (not ref or re.fullmatch(r'[A-Za-z0-9_./-]+', ref)), 'run-path-mismatch')
    require(run['repository']['id'] == repo_id and run['repository']['full_name'] == REPOSITORY and
            run['head_repository']['id'] == repo_id and run['head_repository']['full_name'] == REPOSITORY,
            'foreign-run-repository')
    require(run['head_sha'] == s['reviewed_sha'], 'run-head-mismatch')
    event = 'pull_request' if s['policy'] == 'rehearsal-pr' else 'push'
    require(run['event'] == event, 'run-event-mismatch')
    if event == 'push':
        require(run['head_branch'] == 'main' and s['source_sha'] == s['reviewed_sha'], 'main-source-mismatch')
    else:
        require(any(pr['number'] == s['pr_number'] for pr in run['pull_requests']), 'run-pr-mismatch')


def selected_job(api, s):
    jobs, total = [], None
    for page in range(1, 4):
        result = api.metadata(f'/actions/runs/{s["run_id"]}/attempts/{s["run_attempt"]}/jobs?per_page=100&page={page}')
        count = result['total_count']
        require(positive(count) and count <= 300 and (total is None or total == count), 'job-list-limit-or-change')
        total = count
        require(isinstance(result['jobs'], list) and len(result['jobs']) <= 100, 'invalid-job-list')
        jobs.extend(result['jobs'])
        require(len(jobs) <= total and len({j['id'] for j in jobs}) == len(jobs), 'invalid-job-list')
        if len(jobs) == total:
            break
        require(len(result['jobs']) == 100, 'incomplete-job-list')
    require(len(jobs) == total, 'incomplete-job-list')
    matches = [job for job in jobs if job['id'] == s['producer_job_id']]
    require(len(matches) == 1, 'job-not-in-selected-attempt')
    job = matches[0]
    require(job['name'] == JOB and job['run_id'] == s['run_id'] and
            job['head_sha'] == s['reviewed_sha'], 'producer-job-mismatch')
    require(job['status'] == 'completed' and job['conclusion'] == 'success', 'producer-job-not-successful')
    return job


def verified_selection(api, s):
    validate_selectors(s)
    repo = api.metadata('')
    require(repo['full_name'] == REPOSITORY and positive(repo['id']), 'repository-mismatch')
    workflow = api.metadata('/actions/workflows/ci.yml')
    require(workflow['path'] == WORKFLOW and positive(workflow['id']), 'workflow-mismatch')
    run_path = f'/actions/runs/{s["run_id"]}'
    run = api.metadata(run_path)
    validate_run(run, s, repo['id'], workflow['id'])
    job = selected_job(api, s)
    if s['policy'] == 'rehearsal-pr':
        pr = api.metadata(f'/pulls/{s["pr_number"]}')
        require(pr['number'] == s['pr_number'] and pr['head']['sha'] == s['reviewed_sha'] and
                pr['base']['sha'] == s['base_sha'], 'pr-context-moved-or-mismatched')
        for side in ('head', 'base'):
            require(pr[side]['repo']['id'] == repo['id'] and
                    pr[side]['repo']['full_name'] == REPOSITORY, 'foreign-pr-repository')
    commits = {}
    for sha in {s['reviewed_sha'], s['source_sha']}:
        data = api.metadata('/git/commits/' + sha)
        require(data['sha'] == sha, 'commit-mismatch')
        commits[sha] = data
    source, reviewed = commits[s['source_sha']], commits[s['reviewed_sha']]
    require(source['tree']['sha'] == s['source_tree'] and reviewed['tree']['sha'] == s['reviewed_tree'],
            'commit-tree-mismatch')
    parents = [parent['sha'] for parent in source['parents']]
    require(all(isinstance(sha, str) and re.fullmatch('[0-9a-f]{40}', sha) for sha in parents), 'invalid-parents')
    if s['source_sha'] != s['reviewed_sha']:
        require(s['policy'] == 'rehearsal-pr' and parents == [s['base_sha'], s['reviewed_sha']], 'synthetic-merge-mismatch')
    artifact = api.metadata(f'/actions/artifacts/{s["artifact_id"]}')
    require(artifact['id'] == s['artifact_id'] and artifact['name'] == ARTIFACT and
            artifact['expired'] is False, 'artifact-identity-or-expiry')
    require(positive(artifact['size_in_bytes']) and artifact['size_in_bytes'] <= stager.MAX_ARCHIVE,
            'artifact-size-limit')
    require(isinstance(artifact['digest'], str) and re.fullmatch('sha256:[0-9a-f]{64}', artifact['digest']),
            'artifact-digest-unavailable')
    binding = artifact['workflow_run']
    require(binding['id'] == s['run_id'] and binding['repository_id'] == repo['id'] and
            binding['head_repository_id'] == repo['id'] and binding['head_sha'] == s['reviewed_sha'] and
            binding['head_branch'] == run['head_branch'], 'artifact-run-mismatch')
    require(timestamp(run['run_started_at']) <= timestamp(job['started_at']) <=
            timestamp(artifact['created_at']) <= timestamp(job['completed_at']) <= timestamp(run['updated_at']),
            'artifact-job-window-mismatch')
    archive = api.archive(s['artifact_id'])
    require(len(archive) == artifact['size_in_bytes'] and
            stager.digest(archive) == artifact['digest'][7:], 'archive-digest-or-size-mismatch')
    # Deriving the payload hash is safe only AFTER the authenticated outer digest.
    with zipfile.ZipFile(io.BytesIO(archive)) as package:
        entries = package.infolist()
        require(len(entries) == 4 and {e.filename for e in entries} == stager.OUTER, 'unexpected-package-entries')
        entry = package.getinfo('payload.tar.gz')
        require(0 <= entry.file_size <= stager.MAX_ARCHIVE, 'payload-size-limit')
        with package.open(entry) as payload:
            payload_hash = stager.digest(payload.read(stager.MAX_ARCHIVE + 1))
    # Closed schema: never merge API JSON or caller dictionaries into output.
    selection = {
        'schema_version': 1, 'repository': REPOSITORY, 'workflow': WORKFLOW,
        'artifact': ARTIFACT, 'run_id': str(s['run_id']), 'run_attempt': str(s['run_attempt']),
        'artifact_id': str(s['artifact_id']), 'conclusion': 'success', 'event': run['event'],
        'run_head_sha': s['reviewed_sha'], 'reviewed_sha': s['reviewed_sha'],
        'reviewed_tree': s['reviewed_tree'], 'source_sha': s['source_sha'],
        'source_tree': s['source_tree'], 'source_parents': parents,
        'archive_sha256': artifact['digest'][7:], 'payload_sha256': payload_hash,
    }
    stager.browser_files(stager.read_package(archive, selection))
    validate_run(api.metadata(run_path), s, repo['id'], workflow['id'])
    verification = {
        'schema_version': 1, 'policy': s['policy'], 'repository_id': repo['id'],
        'workflow_id': workflow['id'], 'producer_job_id': s['producer_job_id'],
        'job_association': 'selected-attempt-membership-and-creation-time-correlation-not-attestation',
        'job_started_at': job['started_at'], 'job_completed_at': job['completed_at'],
        'artifact_created_at': artifact['created_at'],
        'deployment_authorized': False,
    }
    return archive, selection, verification


def verify_to_directory(api, selectors, destination):
    destination = Path(destination).absolute()
    parent = destination.parent
    require(parent.is_dir() and parent.resolve() == parent and
            parent.stat().st_uid == os.getuid() and parent.stat().st_mode & 0o077 == 0,
            'output-parent-must-be-private-owned-directory')
    require(not destination.exists() and not destination.is_symlink(), 'output-already-exists')
    archive, selection, verification = verified_selection(api, selectors)
    temporary = Path(tempfile.mkdtemp(prefix='.producer-', dir=parent))
    try:
        (temporary / 'archive.zip').write_bytes(archive)
        for name, value in [('selection.json', selection), ('verification.json', verification)]:
            (temporary / name).write_text(json.dumps(value, indent=2) + '\n')
        destination.mkdir()
        try:
            os.rename(temporary, destination)
        except BaseException:
            destination.rmdir()
            raise
    finally:
        if temporary.exists():
            shutil.rmtree(temporary)
    return selection


class Parser(argparse.ArgumentParser):
    def error(self, message):
        raise Rejected('invalid-arguments-use-help')


def main(argv=None):
    try:
        parser = Parser(description=__doc__)
        for key in ('run-id', 'run-attempt', 'artifact-id', 'producer-job-id'):
            parser.add_argument('--' + key, type=int, required=True)
        for key in ('reviewed-sha', 'reviewed-tree', 'source-sha', 'source-tree', 'output'):
            parser.add_argument('--' + key, required=True)
        parser.add_argument('--policy', required=True, choices=['rehearsal-pr', 'main-push'])
        parser.add_argument('--pr-number', type=int)
        parser.add_argument('--base-sha')
        args = vars(parser.parse_args(argv))
        output = args.pop('output')
        validate_selectors(args)
        verify_to_directory(GitHub(os.environ.get('GITHUB_TOKEN')), args, output)
        print('producer-verified; deployment-not-authorized')
        return 0
    except Rejected as error:
        print('verification rejected: ' + str(error), file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print('verification interrupted', file=sys.stderr)
        return 130
    except Exception:
        # Malformed JSON, archive, IO and network exceptions can contain URLs,
        # signed query strings or person metadata. Never echo those exceptions.
        print('verification failed: invalid-response-or-transport', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
