import contextlib
import copy
import gzip
import io
import json
from pathlib import Path
import runpy
import stat
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import warnings
import zipfile

import stage_artifact as stage


def entry(name, content=b'', kind=tarfile.REGTYPE):
    info = tarfile.TarInfo(name)
    info.size = len(content)
    info.type = kind
    return info, content


def tar_bytes(entries=None):
    if entries is None:
        entries = [entry(stage.ROOT, kind=tarfile.DIRTYPE),
                   entry(stage.ROOT + '/browser', kind=tarfile.DIRTYPE),
                   entry(stage.BROWSER + 'index.html', b'<html><base href="/app/"></html>'),
                   entry(stage.BROWSER + 'assets/main.js', b'original bytes'),
                   entry(stage.ROOT + '/3rdpartylicenses.txt', b'license')]
    output = io.BytesIO()
    with tarfile.open(fileobj=output, mode='w', format=tarfile.PAX_FORMAT) as archive:
        for info, content in entries:
            archive.addfile(info, io.BytesIO(content))
    return output.getvalue()


def selection():
    return {'schema_version': 1, 'repository': 'sneat-co/amastage',
            'workflow': '.github/workflows/ci.yml', 'artifact': 'amastage-app-production',
            'conclusion': 'success', 'run_id': '123', 'run_attempt': '1', 'artifact_id': '456',
            'source_sha': 'a' * 40, 'source_tree': 'b' * 40,
            'reviewed_sha': 'c' * 40, 'reviewed_tree': 'b' * 40, 'run_head_sha': 'c' * 40,
            'source_parents': ['d' * 40, 'c' * 40], 'event': 'pull_request',
            'archive_sha256': '0' * 64, 'payload_sha256': '0' * 64}


def package(expanded=None, mutate=None):
    selected = selection()
    payload = gzip.compress(tar_bytes() if expanded is None else expanded)
    selected['payload_sha256'] = stage.digest(payload)
    manifest = {key: selected[key] for key in ['schema_version', 'artifact', 'source_sha', 'repository', 'run_id']}
    members = [('manifest.json', json.dumps(manifest).encode()),
               ('source-sha', (selected['source_sha'] + '\n').encode()),
               ('payload.tar.gz.sha256', (selected['payload_sha256'] + '  payload.tar.gz\n').encode()),
               ('payload.tar.gz', payload)]
    if mutate:
        mutate(members)
    output = io.BytesIO()
    with warnings.catch_warnings(), zipfile.ZipFile(output, 'w', zipfile.ZIP_DEFLATED) as archive:
        warnings.simplefilter('ignore', UserWarning)
        for name, content in members:
            archive.writestr(name, content)
    content = output.getvalue()
    selected['archive_sha256'] = stage.digest(content)
    return content, selected


class StagingTest(unittest.TestCase):
    def test_selection_boundaries(self):
        stage.validate_selection(selection())
        direct = selection()
        direct.update(source_sha=direct['reviewed_sha'], event='push')
        stage.validate_selection(direct)
        changes = {'schema_version': 2, 'repository': 'attacker/amastage', 'workflow': 'other.yml',
                   'artifact': 'other', 'conclusion': 'failure', 'run_id': '0', 'run_attempt': '-1',
                   'artifact_id': 'bad', 'source_sha': 'no', 'source_tree': 'e' * 40,
                   'reviewed_sha': 'e' * 40, 'reviewed_tree': 'bad', 'run_head_sha': 'e' * 40,
                   'archive_sha256': 'bad', 'payload_sha256': 'bad', 'source_parents': [],
                   'event': 'workflow_dispatch'}
        for key, value in changes.items():
            with self.subTest(key=key), self.assertRaises(ValueError):
                invalid = selection()
                invalid[key] = value
                stage.validate_selection(invalid)
        direct['event'] = 'workflow_dispatch'
        with self.assertRaisesRegex(ValueError, 'unsupported producer event'):
            stage.validate_selection(direct)

    def test_archive_identity_and_bounds(self):
        archive, selected = package()
        self.assertEqual(stage.read_package(archive, selected), tar_bytes())
        with self.assertRaisesRegex(ValueError, 'archive digest'):
            stage.read_package(archive + b'changed', selected)
        wrong = copy.deepcopy(selected)
        wrong['payload_sha256'] = 'f' * 64
        with self.assertRaisesRegex(ValueError, 'payload digest'):
            stage.read_package(archive, wrong)
        for field, content in [('manifest.json', b'{}'), ('source-sha', b'wrong'),
                               ('manifest.json', b'{"source_sha":"bad","source_sha":"other"}'),
                               ('manifest.json', b'{"repository":"bad","repository":"sneat-co/amastage"}'),
                               ('payload.tar.gz.sha256', b'wrong')]:
            bad, receipt = package(mutate=lambda members: members.__setitem__(
                next(i for i, item in enumerate(members) if item[0] == field), (field, content)))
            with self.subTest(field=field), self.assertRaises(ValueError):
                stage.read_package(bad, receipt)
        for mutation in [lambda m: m.append(m[0]), lambda m: m.pop(),
                         lambda m: m.__setitem__(0, ('../manifest.json', b'{}')),
                         lambda m: m.__setitem__(0, ('manifest.json', b'x' * 16385))]:
            bad, receipt = package(mutate=mutation)
            with self.assertRaises(ValueError):
                stage.read_package(bad, receipt)
        for mode in [stat.S_IFLNK, stat.S_IFDIR, stat.S_IFCHR]:
            def special(members):
                info = zipfile.ZipInfo('manifest.json')
                info.external_attr = (mode | 0o700) << 16
                members[0] = (info, b'{}')
            bad, receipt = package(mutate=special)
            with self.assertRaisesRegex(ValueError, 'regular file'):
                stage.read_package(bad, receipt)
        with patch.object(stage, 'MAX_ARCHIVE', len(archive) - 1):
            with self.assertRaisesRegex(ValueError, 'archive exceeds'):
                stage.read_package(archive, selected)
        with patch.object(stage, 'MAX_EXPANDED', 1024):
            with self.assertRaisesRegex(ValueError, 'expansion exceeds'):
                stage.read_package(archive, selected)

    def test_payload_paths_types_and_size(self):
        index = entry(stage.BROWSER + 'index.html', b'<base href="/app/">')
        for path in ['/etc/passwd', '../outside', stage.BROWSER + '../outside',
                     stage.BROWSER + 'a//b', stage.BROWSER + './b',
                     stage.BROWSER + 'a\\b', stage.BROWSER + 'a\nb',
                     'other/file', stage.ROOT + '/server.js']:
            with self.subTest(path=path), self.assertRaises(ValueError):
                stage.browser_files(tar_bytes([index, entry(path, b'bad')]))
        for kind in [tarfile.SYMTYPE, tarfile.LNKTYPE, tarfile.FIFOTYPE, tarfile.CHRTYPE]:
            with self.subTest(kind=kind), self.assertRaises(ValueError):
                stage.browser_files(tar_bytes([index, entry(stage.BROWSER + 'link', kind=kind)]))
        for extra in [[index], [entry('outside', kind=tarfile.DIRTYPE)],
                      [entry(stage.BROWSER + 'dir', b'data', tarfile.DIRTYPE)],
                      [entry(stage.BROWSER + 'x', b'file'), entry(stage.BROWSER + 'x/y', b'child')],
                      [entry(stage.BROWSER + 'x/y', b'child'), entry(stage.BROWSER + 'x', b'file')],
                      [entry(stage.BROWSER + 'x', b'file'), entry(stage.BROWSER + 'x/y', kind=tarfile.DIRTYPE)]]:
            with self.assertRaises(ValueError):
                stage.browser_files(tar_bytes([index] + extra))
        extension = entry(stage.BROWSER + 'extended', b'x')
        extension[0].pax_headers = {'comment': 'unsupported'}
        with self.assertRaisesRegex(ValueError, 'extension'):
            stage.browser_files(tar_bytes([index, extension]))
        with patch.object(stage, 'MAX_ENTRIES', 1):
            with self.assertRaisesRegex(ValueError, 'too many'):
                stage.browser_files(tar_bytes())
        with patch.object(stage, 'MAX_FILE', 1):
            with self.assertRaisesRegex(ValueError, 'file exceeds'):
                stage.browser_files(tar_bytes())
        with self.assertRaisesRegex(ValueError, 'index missing'):
            stage.browser_files(tar_bytes([]))
        for html in [b'<base href="/">', b'<html></html>', b'<base href="/app/"><base href="/app/">',
                     b'<base href=/><base href="/app/">', b'<!-- <base href="/app/"> -->',
                     b'<base href="/app/" href="/">', b'<base>']:
            with self.assertRaisesRegex(ValueError, '/app/ base'):
                stage.browser_files(tar_bytes([entry(stage.BROWSER + 'index.html', html)]))
        for name in ['_headers', '_redirects', '_worker.js', '.assetsignore', '.hidden/a']:
            with self.assertRaisesRegex(ValueError, 'control file'):
                stage.browser_files(tar_bytes([index, entry(stage.BROWSER + name, b'control')]))

    def test_stage_keeps_bytes_and_leaves_no_partial_output(self):
        archive, selected = package()
        with tempfile.TemporaryDirectory() as root:
            root = Path(root)
            source = root / 'artifact.zip'
            source.write_bytes(archive)
            destination = root / 'staged'
            receipt = stage.stage(source, selected, destination)
            self.assertEqual((destination / 'browser/assets/main.js').read_bytes(), b'original bytes')
            self.assertEqual(json.loads((destination / 'receipt.json').read_text()), receipt)
            self.assertFalse((destination / 'browser/3rdpartylicenses.txt').exists())
            self.assertEqual((destination / '3rdpartylicenses.txt').read_bytes(), b'license')
            self.assertEqual(receipt['license_sha256'], stage.digest(b'license'))
            self.assertEqual(source.read_bytes(), archive)
            with self.assertRaisesRegex(ValueError, 'destination already'):
                stage.stage(source, selected, destination)
            symlink = root / 'symlink'
            symlink.symlink_to(root / 'absent')
            with self.assertRaisesRegex(ValueError, 'destination already'):
                stage.stage(source, selected, symlink)
            failed = root / 'failed'
            with patch.object(stage.os, 'rename', side_effect=OSError('simulated publication failure')):
                with self.assertRaises(OSError):
                    stage.stage(source, selected, failed)
            self.assertFalse(failed.exists())
            self.assertEqual(list(root.glob('.amastage-stage-*')), [])
            receipt_file = root / 'selection.json'
            receipt_file.write_text(json.dumps(selected))
            with patch.object(sys, 'argv', ['stage_artifact.py', '--archive', str(source),
                                           '--selection', str(receipt_file), '--destination', str(root / 'cli')]):
                with contextlib.redirect_stdout(io.StringIO()) as output:
                    runpy.run_path(str(Path(stage.__file__)), run_name='__main__')
            self.assertEqual(json.loads(output.getvalue()), receipt)


if __name__ == '__main__':
    unittest.main()
