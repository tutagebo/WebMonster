#!/usr/bin/env python3
"""Exercise both DB init scripts without a cluster: python3 res/main/tests/test_database_wait.py.

Uses the host's timeout command with a shortened duration and a fake MySQL client.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import textwrap
import unittest

REPO = Path(__file__).resolve().parents[3]
MANIFESTS = (
    REPO / 'res/main/k8s/apps/powerid/api-patch.yaml',
    REPO / 'res/k3s-simple/api.yaml',
)
TIMEOUT = shutil.which('timeout')
MOCK = '''#!/usr/bin/env python3
import json, os, pathlib, sys, time
name = pathlib.Path(sys.argv[0]).name
state = pathlib.Path(os.environ['WAIT_TEST_STATE'])
if name == 'timeout':
    (state / 'timeout.json').write_text(json.dumps(sys.argv[1:3]))
    os.execv(os.environ['WAIT_TEST_TIMEOUT'], [os.environ['WAIT_TEST_TIMEOUT'],
        '--kill-after=0.1s', '0.5s', *sys.argv[3:]])
if name == 'sleep':
    time.sleep(0.01)
    sys.exit(0)
calls = state / 'mysql.jsonl'
with calls.open('a') as f:
    f.write(json.dumps(sys.argv[1:]) + '\\n')
mode = os.environ['WAIT_TEST_MODE']
if mode == 'hang':
    time.sleep(30)
count = len(calls.read_text().splitlines())
sys.exit(0 if mode == 'ready' or (mode == 'retry' and count >= 2) else 1)
'''


def wait_script(manifest):
    # Extract the literal shell block, keeping tests independent of YAML packages.
    section = manifest.read_text().split('          command:\n', 1)[1]
    return textwrap.dedent(section.split('            - |\n', 1)[1]
                           .split('          envFrom:\n', 1)[0])


@unittest.skipUnless(TIMEOUT, 'GNU timeout is required')
class DatabaseWaitTests(unittest.TestCase):
    def run_wait(self, manifest, mode):
        with tempfile.TemporaryDirectory(prefix='powerid-db-wait-') as temporary:
            state = Path(temporary)
            for name in ('mysql', 'timeout', 'sleep'):
                executable = state / name
                executable.write_text(MOCK)
                executable.chmod(0o755)
            env = dict(os.environ, PATH=str(state) + os.pathsep + os.environ['PATH'],
                       WAIT_TEST_STATE=str(state), WAIT_TEST_TIMEOUT=TIMEOUT,
                       WAIT_TEST_MODE=mode, MYSQL_HOST='db', MYSQL_PORT='3306',
                       MYSQL_USER='binbin', MYSQL_DATABASE='binbin', MYSQL_PWD='test-secret')
            result = subprocess.run(['sh', '-ec', wait_script(manifest)], env=env,
                                    text=True, capture_output=True, timeout=3)
            calls = [json.loads(line) for line in (state / 'mysql.jsonl').read_text().splitlines()]
            self.assertEqual(json.loads((state / 'timeout.json').read_text()),
                             ['--kill-after=5s', '600s'])
            self.assertNotIn('test-secret', result.stdout + result.stderr)
            return result, calls

    def test_ready_database_succeeds(self):
        for manifest in MANIFESTS:
            with self.subTest(manifest=manifest):
                result, calls = self.run_wait(manifest, 'ready')
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(len(calls), 1)
                for argument in ('--host=db', '--port=3306', '--user=binbin',
                                 '--database=binbin', '--execute=SELECT 1'):
                    self.assertIn(argument, calls[0])

    def test_database_becoming_ready_succeeds_after_retry(self):
        for manifest in MANIFESTS:
            with self.subTest(manifest=manifest):
                result, calls = self.run_wait(manifest, 'retry')
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(len(calls), 2)
                self.assertIn('Waiting for database readiness', result.stdout)

    def test_unavailable_database_times_out(self):
        for manifest in MANIFESTS:
            with self.subTest(manifest=manifest):
                result, calls = self.run_wait(manifest, 'unavailable')
                self.assertNotEqual(result.returncode, 0)
                self.assertGreater(len(calls), 1)
                self.assertIn('Database readiness timed out', result.stderr)

    def test_hung_mysql_client_is_also_bounded(self):
        for manifest in MANIFESTS:
            with self.subTest(manifest=manifest):
                result, calls = self.run_wait(manifest, 'hang')
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(len(calls), 1)
                self.assertIn('Database readiness timed out', result.stderr)


if __name__ == '__main__':
    unittest.main(verbosity=2)
