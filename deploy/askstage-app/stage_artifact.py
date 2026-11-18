"""Offline staging of one independently reviewed GitHub artifact; never deploys.

The selection JSON is TRUSTED operator input, obtained independently of the ZIP.
It records verified producer/run identity and commit-tree parity. This tool checks
that immutable archive bytes match that selection, not that GitHub signed it.
"""
import argparse
import gzip
import hashlib
from html.parser import HTMLParser
import io
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import stat
import tarfile
import tempfile
import zipfile

MAX_ARCHIVE = 32 * 1024 * 1024
MAX_EXPANDED = 64 * 1024 * 1024
MAX_FILE = 16 * 1024 * 1024
MAX_ENTRIES = 2048
ROOT = 'dist/apps/askstage-app'
BROWSER = ROOT + '/browser/'
OUTER = {'manifest.json', 'source-sha', 'payload.tar.gz.sha256', 'payload.tar.gz'}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, 'duplicate JSON identity key')
        result[key] = value
    return result


class BaseParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.bases = []

    def handle_starttag(self, tag, attrs):
        if tag == 'base':
            self.bases.append([value for name, value in attrs if name == 'href'])


def validate_selection(selection):
    require(selection['schema_version'] == 1, 'unsupported selection schema')
    require(selection['repository'] == 'sneat-co/askstage', 'wrong producer repository')
    require(selection['workflow'] == '.github/workflows/ci.yml', 'wrong producer workflow')
    require(selection['artifact'] == 'askstage-app-production', 'wrong artifact name')
    require(selection['conclusion'] == 'success', 'producer run must have succeeded')
    for key in ['run_id', 'run_attempt', 'artifact_id']:
        require(re.fullmatch(r'[1-9][0-9]*', str(selection[key])), 'invalid ' + key)
    for key in ['source_sha', 'source_tree', 'reviewed_sha', 'reviewed_tree', 'run_head_sha']:
        require(re.fullmatch(r'[0-9a-f]{40}', selection[key]), 'invalid ' + key)
    for key in ['archive_sha256', 'payload_sha256']:
        require(re.fullmatch(r'[0-9a-f]{64}', selection[key]), 'invalid ' + key)
    require(selection['source_tree'] == selection['reviewed_tree'], 'built tree differs from reviewed tree')
    require(selection['run_head_sha'] == selection['reviewed_sha'], 'run head differs from reviewed source')
    if selection['source_sha'] != selection['reviewed_sha']:
        require(selection['event'] == 'pull_request' and
                len(selection['source_parents']) == 2 and
                selection['source_parents'][1] == selection['reviewed_sha'],
                'built commit is not the selected pull request merge')
    require(selection['event'] in ('pull_request', 'push'), 'unsupported producer event')


def read_package(archive, selection):
    validate_selection(selection)
    require(len(archive) <= MAX_ARCHIVE, 'archive exceeds size limit')
    require(digest(archive) == selection['archive_sha256'], 'archive digest mismatch')
    with zipfile.ZipFile(io.BytesIO(archive)) as package:
        entries = package.infolist()
        require(len(entries) == len(OUTER) and {e.filename for e in entries} == OUTER,
                'unexpected or duplicate package entries')
        contents = {}
        for entry in entries:
            mode = entry.external_attr >> 16
            require(not entry.is_dir() and stat.S_IFMT(mode) in (0, stat.S_IFREG),
                    'package entry is not a regular file')
            limit = MAX_ARCHIVE if entry.filename == 'payload.tar.gz' else 16384
            require(0 <= entry.file_size <= limit, 'package entry exceeds size limit')
            with package.open(entry) as source:
                content = source.read(limit + 1)
            require(len(content) == entry.file_size, 'package entry size mismatch')
            contents[entry.filename] = content
    manifest = json.loads(contents['manifest.json'], object_pairs_hook=unique_object)
    require(manifest == {
        'schema_version': 1, 'artifact': selection['artifact'],
        'source_sha': selection['source_sha'], 'repository': selection['repository'],
        'run_id': str(selection['run_id']),
    }, 'manifest does not match selected producer/run/source')
    require(contents['source-sha'].decode().strip() == selection['source_sha'], 'source-sha mismatch')
    payload = contents['payload.tar.gz']
    require(digest(payload) == selection['payload_sha256'], 'payload digest mismatch')
    checksum = contents['payload.tar.gz.sha256'].decode().strip()
    require(checksum == selection['payload_sha256'] + '  payload.tar.gz', 'payload checksum mismatch')
    # Bound the gzip expansion BEFORE handing headers to tarfile. A forged tar
    # size/PAX record cannot cause an unbounded read or extraction.
    with gzip.GzipFile(fileobj=io.BytesIO(payload)) as compressed:
        expanded = compressed.read(MAX_EXPANDED + 1)
    require(len(expanded) <= MAX_EXPANDED, 'payload expansion exceeds size limit')
    return expanded


def browser_files(expanded):
    files = {}
    seen = set()
    with tarfile.open(fileobj=io.BytesIO(expanded), mode='r:') as archive:
        for entry in archive:
            require(len(seen) < MAX_ENTRIES, 'too many payload entries')
            name = entry.name
            require(name and not name.startswith('/') and '\\' not in name and
                    not any(c in name for c in '\x00\r\n') and
                    all(part not in ('', '.', '..') for part in name.split('/')),
                    'unsafe payload path')
            require(name not in seen, 'duplicate payload path')
            seen.add(name)
            require(entry.type in (tarfile.REGTYPE, tarfile.AREGTYPE, tarfile.DIRTYPE) and
                    not entry.sparse and not entry.pax_headers,
                    'unsupported payload entry type or extension')
            require(0 <= entry.size <= MAX_FILE, 'payload file exceeds size limit')
            for parent in PurePosixPath(name).parents:
                require(str(parent) not in files, 'file/directory collision')
            if entry.isdir():
                require(name in (ROOT, ROOT + '/browser') or name.startswith(BROWSER),
                        'directory outside artifact browser root')
                require(entry.size == 0, 'directory contains data')
                continue
            require(name.startswith(BROWSER) or name == ROOT + '/3rdpartylicenses.txt',
                    'file outside artifact browser root')
            # All ancestor names must be directories, regardless of tar order.
            require(not any(other.startswith(name + '/') for other in seen), 'file/directory collision')
            content = archive.extractfile(entry).read(MAX_FILE + 1)
            require(len(content) == entry.size, 'payload file size mismatch')
            files[name] = content
    index = files.get(BROWSER + 'index.html')
    require(index is not None, 'browser index missing')
    # This is a compatibility check of untouched build output, never a rewrite.
    parser = BaseParser()
    parser.feed(index.decode('utf-8'))
    parser.close()
    require(parser.bases == [['/app/']], 'browser index must have exactly one /app/ base')
    public = {name[len(BROWSER):]: content for name, content in files.items() if name.startswith(BROWSER)}
    require(not any(PurePosixPath(name).name in ('_worker.js', '_headers', '_redirects', '.assetsignore')
                    or any(part.startswith('.') for part in PurePosixPath(name).parts)
                    for name in public), 'unsupported browser control file')
    return public, files.get(ROOT + '/3rdpartylicenses.txt')


def stage(archive_path, selection, destination):
    destination = Path(destination)
    require(not destination.exists() and not destination.is_symlink(), 'destination already exists')
    # Caller supplies a private, existing staging parent. No archive-controlled
    # paths are ever extracted through tar/zip helpers or into existing trees.
    with open(archive_path, 'rb') as source:
        archive = source.read(MAX_ARCHIVE + 1)
    files, license_notice = browser_files(read_package(archive, selection))
    temporary = Path(tempfile.mkdtemp(prefix='.askstage-stage-', dir=destination.parent))
    try:
        browser = temporary / 'browser'
        browser.mkdir()
        for name, content in files.items():
            target = browser / name
            target.parent.mkdir(parents=True, exist_ok=True)
            with target.open('xb') as output:
                output.write(content)
        receipt = {'selection': selection, 'files': {name: digest(content) for name, content in files.items()}}
        if license_notice is not None:
            (temporary / '3rdpartylicenses.txt').write_bytes(license_notice)
            receipt['license_sha256'] = digest(license_notice)
        (temporary / 'receipt.json').write_text(json.dumps(receipt, indent=2) + '\n')
        # The destination must remain unused in this private parent. Reserve it
        # with mkdir so even an accidentally existing empty directory is refused.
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
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--archive', required=True)
    parser.add_argument('--selection', required=True, help='trusted independently verified identity receipt')
    parser.add_argument('--destination', required=True, help='new directory in a private existing parent')
    args = parser.parse_args()
    receipt = stage(args.archive, json.loads(Path(args.selection).read_text(), object_pairs_hook=unique_object), args.destination)
    print(json.dumps(receipt, indent=2))


if __name__ == '__main__':
    main()
