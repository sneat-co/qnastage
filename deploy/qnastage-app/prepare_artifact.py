"""Prepare verified build bytes and inert runtime files; never deploy them."""
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

import stage_artifact as stager
import verify_producer as verifier

WORKFLOW = '.github/workflows/app-artifact-prepare.yml'
DEPLOY = '.github/workflows/deploy-qnastage-app.yml'
# Entry workflow -> events allowed to run it. DEPLOY calls WORKFLOW as a
# reusable workflow, so the github context (event, ref, workflow ref and sha)
# is the caller's; the local callee is resolved at that same commit.
ENTRIES = {WORKFLOW: ('workflow_dispatch',), DEPLOY: ('workflow_run', 'workflow_dispatch')}
RUNTIME = ('deploy/qnastage-app/worker.mjs', 'deploy/qnastage-app/wrangler.jsonc')
TOOLS = (WORKFLOW, 'deploy/qnastage-app/prepare_artifact.py',
         'deploy/qnastage-app/verify_producer.py', 'deploy/qnastage-app/stage_artifact.py')
MAX_BLOB = 256 * 1024
require = verifier.require


def git(root, *args):
    return subprocess.run(['git', '-C', str(root), *args], check=True,
                          stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout


def trusted_context(env, root):
    entries = [path for path in ENTRIES
               if env['GITHUB_WORKFLOW_REF'] == verifier.REPOSITORY + '/' + path + '@refs/heads/main']
    require(env['GITHUB_REPOSITORY'] == verifier.REPOSITORY and len(entries) == 1 and
            env['GITHUB_EVENT_NAME'] in ENTRIES[entries[0]] and
            env['GITHUB_REF'] == 'refs/heads/main',
            'untrusted-workflow-context')
    entry = entries[0]
    sha = env['GITHUB_WORKFLOW_SHA']
    require(re.fullmatch('[0-9a-f]{40}', sha), 'invalid-workflow-sha')
    require(git(root, 'rev-parse', 'HEAD').decode().strip() == sha, 'checkout-workflow-mismatch')
    hashes = {}
    for path in TOOLS + ((entry,) if entry != WORKFLOW else ()):
        local = root / path
        require(local.is_file() and not local.is_symlink() and local.resolve() == local.absolute(),
                'untrusted-tool-path')
        content = local.read_bytes()
        require(content == git(root, 'show', sha + ':' + path), 'modified-trusted-tool')
        hashes[path] = stager.digest(content)
    ids = {}
    for key in ('GITHUB_RUN_ID', 'GITHUB_RUN_ATTEMPT'):
        require(re.fullmatch('[1-9][0-9]{0,19}', env[key]), 'invalid-preparation-run')
        ids[key.removeprefix('GITHUB_').lower()] = int(env[key])
    return dict(repository=verifier.REPOSITORY, workflow=entry, sha=sha,
                tree=git(root, 'rev-parse', 'HEAD^{tree}').decode().strip(), files=hashes, **ids)


def inputs(env):
    s = {'policy': 'main-push', 'pr_number': None, 'base_sha': None}
    for name in ('run_id', 'run_attempt', 'artifact_id', 'producer_job_id'):
        value = env['INPUT_' + name.upper()]
        require(re.fullmatch('[1-9][0-9]{0,19}', value), 'invalid-selector')
        s[name] = int(value)
    for name in ('sha', 'tree'):
        s['source_' + name] = s['reviewed_' + name] = env['INPUT_SOURCE_' + name.upper()]
    verifier.validate_selectors(s)
    expected = [env['INPUT_EXPECTED_' + name + '_SHA256'] for name in ('WORKER', 'CONFIG')]
    require(all(re.fullmatch('[0-9a-f]{64}', value) for value in expected), 'invalid-runtime-digest')
    return s, dict(zip(RUNTIME, expected))


def runtime_files(api, tree, expected):
    result = api.metadata('/git/trees/' + tree + '?recursive=1')
    require(result['sha'] == tree and result['truncated'] is False and isinstance(result['tree'], list),
            'incomplete-source-tree')
    files, identities = {}, {}
    for path in RUNTIME:
        entries = [entry for entry in result['tree'] if entry.get('path') == path]
        require(len(entries) == 1 and entries[0]['type'] == 'blob' and entries[0]['mode'] == '100644',
                'runtime-file-missing-or-unsafe')
        entry = entries[0]
        require(re.fullmatch('[0-9a-f]{40}', entry['sha']), 'invalid-blob-identity')
        blob = api.metadata('/git/blobs/' + entry['sha'])
        require(blob['sha'] == entry['sha'] and blob['encoding'] == 'base64' and
                type(blob['size']) is int and 0 < blob['size'] <= MAX_BLOB and
                isinstance(blob['content'], str) and len(blob['content']) <= 2 * MAX_BLOB,
                'invalid-runtime-blob')
        # GitHub wraps base64 with line breaks; no other non-alphabet bytes allowed.
        content = base64.b64decode(blob['content'].replace('\n', ''), validate=True)
        require(len(content) == blob['size'], 'runtime-size-mismatch')
        git_sha = hashlib.sha1(b'blob ' + str(len(content)).encode() + b'\0' + content).hexdigest()
        digest = stager.digest(content)
        require(git_sha == entry['sha'] and digest == expected[path], 'runtime-digest-mismatch')
        files[path] = content
        identities[path] = dict(git_blob=git_sha, mode='100644', sha256=digest, bytes=len(content))
    return files, identities


def prepare(api, selectors, expected, context, destination):
    destination = Path(destination).absolute()
    parent = destination.parent
    require(parent.is_dir() and parent.resolve() == parent and
            parent.stat().st_uid == os.getuid() and parent.stat().st_mode & 0o077 == 0,
            'output-parent-must-be-private-owned-directory')
    require(not destination.exists() and not destination.is_symlink(), 'output-already-exists')
    repo = api.metadata('')
    require(repo['full_name'] == verifier.REPOSITORY and repo['private'] is True and
            repo['default_branch'] == 'main', 'private-main-repository-required')
    temporary = Path(tempfile.mkdtemp(prefix='.prepare-', dir=parent))
    try:
        provenance = temporary / 'provenance'
        provenance.mkdir(mode=0o700)
        original = provenance / 'original'
        selection = verifier.verify_to_directory(api, selectors, original)
        dist = temporary / 'dist'
        dist.mkdir(mode=0o700)
        staged = dist / 'qnastage-app-staged'
        stager.stage(original / 'archive.zip', selection, staged)
        # Selected source is read only after both artifact identity and payload safety.
        files, identities = runtime_files(api, selection['source_tree'], expected)
        for path, content in files.items():
            target = temporary / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(content)
            target.chmod(0o644)
        receipt = dict(schema_version=1, trusted_workflow=context, policy='main-push',
                       source_sha=selection['source_sha'], source_tree=selection['source_tree'],
                       runtime_files=identities, deployment_authorized=False,
                       human_review_authorized=False,
                       evidence_sha256={
                           'provenance/original/' + name: stager.digest((original / name).read_bytes())
                           for name in ('archive.zip', 'selection.json', 'verification.json')})
        receipt['evidence_sha256']['dist/qnastage-app-staged/receipt.json'] = stager.digest(
            (staged / 'receipt.json').read_bytes())
        (provenance / 'preparation.json').write_text(json.dumps(receipt, indent=2) + '\n')
        destination.mkdir()
        try:
            os.rename(temporary, destination)
        except BaseException:
            destination.rmdir()
            raise
    finally:
        if temporary.exists():
            shutil.rmtree(temporary)
    return receipt


def main():
    try:
        root = Path(__file__).resolve().parents[2]
        context = trusted_context(os.environ, root)
        selectors, expected = inputs(os.environ)
        api = verifier.GitHub(os.environ.get('GITHUB_TOKEN'))
        prepare(api, selectors, expected, context, os.environ['PREPARATION_OUTPUT'])
        return 0
    except KeyboardInterrupt:
        print('preparation-interrupted', file=sys.stderr)
        return 130
    except verifier.Rejected as error:
        # Rejected carries only fixed verifier/helper diagnostic codes.
        print('preparation-rejected: ' + str(error), file=sys.stderr)
        return 1
    except Exception:
        # Neither API exceptions nor environment/URL/path contents reach logs.
        print('preparation-rejected: check trusted context, immutable selectors and evidence', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
