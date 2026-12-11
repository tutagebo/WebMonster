#!/usr/bin/env python3
"""Run without a cluster: python3 res/main/tests/test_start.py.

Set MICHICA_TEST_KUBECTL to a kubectl executable to also exercise real Kustomize.
All Docker, K3s, sudo, network and cluster operations are replaced with fakes.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

MAIN = Path(__file__).resolve().parents[1]
MOCK = r'''#!/usr/bin/env python3
import base64, json, os, pathlib, subprocess, sys
name=pathlib.Path(sys.argv[0]).name
args=sys.argv[1:]
state_dir=pathlib.Path(os.environ['MOCK_STATE'])
with (state_dir/'calls.jsonl').open('a') as f: f.write(json.dumps([name,*args])+'\n')
if name=='sudo':
    if args==['-v']: sys.exit(0)
    os.execvp(args[0],args)
if name=='ss':
    if os.environ.get('BUSY_PORT'): print('LISTEN 0 128 127.0.0.1:8088')
    sys.exit(0)
if name=='curl':
    if not os.environ.get('MOCK_INSTALL'): sys.exit('unexpected installer download')
    target=pathlib.Path(args[args.index('-o')+1])
    target.write_text('#!/bin/sh\nprintf \'%s\\n\' "$@" > "$MOCK_STATE/install-args"\ncp "$MOCK_BIN/curl" "$MOCK_BIN/k3s"\nchmod 755 "$MOCK_BIN/k3s"\n')
    sys.exit(0)
if name=='docker':
    if args[:3]==['image','save','--help'] and os.environ.get('PLATFORM_SAVE'): print('--platform string')
    if args[:1]==['version']: print('linux/amd64')
    if args[0]=='build' and os.environ.get('BUILD_FAIL'): sys.exit(7)
    if args[0]=='save': sys.stdout.buffer.write(b'mocked-image-archive')
    sys.exit(0)
if name!='k3s': sys.exit('unexpected executable')
if args[0]=='ctr':
    if 'import' in args: assert sys.stdin.buffer.read()==b'mocked-image-archive'
    sys.exit(0)
assert args[0]=='kubectl', args
args=args[1:]
assert args[:4]==['--kubeconfig','/etc/rancher/k3s/k3s.yaml','--server','https://127.0.0.1:6443'], args
args=args[4:]
if args[:1]==['-n']:
    assert args[1]=='michica-local'
    args=args[2:]
p=state_dir/'cluster.json'
state=json.loads(p.read_text()) if p.exists() else {'namespace':False,'secrets':{},'pvc':False}
def save(): p.write_text(json.dumps(state))
if args[:2]==['get','--raw=/readyz']: print('ok')
elif args[:2]==['get','nodes']:
    print('node/mock-node')
    if os.environ.get('MULTI_NODE'): print('node/other-node')
elif args[0]=='wait': print('node/mock-node condition met')
elif args[:2]==['get','storageclass']:
    if not os.environ.get('NO_STORAGE'): print('local-path')
elif args[:2]==['get','namespace']:
    if state['namespace']: print('namespace/michica-local')
elif args[:2]==['get','pvc']:
    if state['pvc']: print('persistentvolumeclaim/data-db-0')
elif args[:2]==['get','secret']:
    if 'name' in args:
        for key in state['secrets']: print('secret/'+key)
    else:
        field=args[-1].split('.data.',1)[1].rstrip('}')
        print(state['secrets'].get(args[2],{}).get(field,''),end='')
elif args[0]=='kustomize':
    real=os.environ.get('MICHICA_TEST_KUBECTL')
    if real:
        run=subprocess.run([real,'kustomize',args[1]],text=True,capture_output=True)
        if run.returncode: sys.stderr.write(run.stderr); sys.exit(run.returncode)
        rendered=run.stdout
    else:
        rendered=pathlib.Path(args[1],'kustomization.yaml').read_text()
    (state_dir/'rendered.yaml').write_text(rendered)
    print(rendered,end='')
elif args[:3]==['create','secret','generic']:
    source=next(a.split('=',1)[1] for a in args if a.startswith('--from-env-file='))
    data={}
    for line in pathlib.Path(source).read_text().splitlines():
        if line and not line.startswith('#'):
            key,value=line.split('=',1)
            data[key]=base64.b64encode(value.encode()).decode()
    print(json.dumps({'kind':'Secret','metadata':{'name':args[3]},'data':data}))
elif args[0]=='apply':
    if '--dry-run=server' in args: sys.exit(0)
    target=args[args.index('-f')+1]
    if target=='-':
        secret=json.load(sys.stdin)
        state['secrets'][secret['metadata']['name']]=secret['data']
    elif target.endswith('/namespace.yaml'): state['namespace']=True
    else: state['pvc']=True
    save()
    print('configured')
elif args[:2]==['rollout','status']: print('successfully rolled out')
elif args[0]=='port-forward': print('Forwarding from 127.0.0.1')
else: sys.exit('unexpected kubectl arguments: '+repr(args))
'''

class StartTests(unittest.TestCase):
    def setUp(self):
        compile(MOCK, "mock-command", "exec")
        self.temp = tempfile.TemporaryDirectory(prefix='michica-start-test-')
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.repo = self.root / 'repository with spaces'
        self.main = self.repo / 'res/main'
        shutil.copytree(MAIN, self.main, ignore=shutil.ignore_patterns('.local', 'tests', 'node_modules'))
        for name in ('backend', 'frontend'):
            target = self.repo / name / 'Dockerfile'
            target.parent.mkdir(parents=True)
            target.write_text('FROM scratch\n')
        self.bin = self.root / 'bin'
        self.bin.mkdir()
        self.state = self.root / 'state'
        self.state.mkdir()
        for name in ('docker', 'k3s', 'sudo', 'ss', 'curl'):
            p = self.bin / name
            p.write_text(MOCK)
            p.chmod(0o755)
        self.env = dict(os.environ, PATH=str(self.bin)+os.pathsep+os.environ['PATH'], MOCK_STATE=str(self.state), MOCK_BIN=str(self.bin))
        self.credentials = self.main / '.local/local'

    def run_start(self, *args, success=True, **env):
        result = subprocess.run(['bash', str(self.main / 'start.sh'), *args],
                                cwd='/', env=dict(self.env, **env), text=True,
                                capture_output=True, timeout=30)
        self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
        return result

    def calls(self):
        p = self.state / 'calls.jsonl'
        return [json.loads(line) for line in p.read_text().splitlines()] if p.exists() else []

    def assert_no_build(self):
        self.assertFalse(any(c[:2] == ['docker', 'build'] for c in self.calls()))

    def test_fresh_start_and_forward(self):
        result = self.run_start('--port', '18088')
        app = self.credentials / 'app.env'
        values = dict(line.split('=', 1) for line in app.read_text().splitlines())
        self.assertEqual(set(values), {'MYSQL_PASSWORD', 'RATE_LIMIT_SECRET'})
        self.assertEqual(len(values['MYSQL_PASSWORD']), 48)
        self.assertEqual(len(values['RATE_LIMIT_SECRET']), 64)
        self.assertEqual(app.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.credentials.stat().st_mode & 0o777, 0o700)
        self.assertNotIn(values['MYSQL_PASSWORD'], result.stdout + result.stderr)
        self.assertNotIn(values['RATE_LIMIT_SECRET'], result.stdout + result.stderr)
        calls = self.calls()
        self.assertTrue(any('18088:80' in c and '--address=127.0.0.1' in c for c in calls))
        self.assertTrue(any('statefulset/db' in c for c in calls))
        rendered = (self.state / 'rendered.yaml').read_text()
        self.assertIn('PUBLIC_URL', rendered)
        self.assertIn('http://localhost:18088', rendered)
        self.assertNotIn('replace-me', rendered)
        self.assertFalse(list(self.credentials.glob('run.*')))
        if self.env.get('MICHICA_TEST_KUBECTL'):
            self.assertRegex(rendered, r'image: michica-api:local-')
            self.assertRegex(rendered, r'image: michica-frontend:local-')

    def test_rerun_reuses_credentials_and_changes_image_tag(self):
        self.run_start('--no-port-forward')
        before = {p.name: p.read_bytes() for p in self.credentials.glob('*.env')}
        first = (self.state / 'rendered.yaml').read_text()
        self.run_start('--no-port-forward', '--install-k3s')
        self.assertEqual(before, {p.name: p.read_bytes() for p in self.credentials.glob('*.env')})
        self.assertNotEqual(first, (self.state / 'rendered.yaml').read_text())
        self.assertFalse(any(c[0] == 'curl' for c in self.calls()))
        self.assertFalse(any('port-forward' in c for c in self.calls()))

    def test_existing_database_missing_credentials_stops_before_build(self):
        (self.state / 'cluster.json').write_text(json.dumps({'namespace': True, 'secrets': {}, 'pvc': True}))
        result = self.run_start('--no-port-forward', success=False)
        self.assertIn('既存Secret/PVC', result.stderr)
        self.assertFalse((self.credentials / 'app.env').exists())
        self.assert_no_build()

    def test_changed_database_password_is_rejected(self):
        self.run_start('--no-port-forward')
        p = self.credentials / 'database.env'
        p.write_text('MYSQL_ROOT_PASSWORD=' + 'a'*48 + '\n')
        (self.state / 'calls.jsonl').unlink()
        result = self.run_start('--no-port-forward', success=False)
        self.assertIn('既存Secretと異なります', result.stderr)
        self.assertNotIn('changed-password', result.stderr)
        self.assert_no_build()

    def test_missing_database_secret_or_key_stops_before_build(self):
        self.run_start('--no-port-forward')
        state_file = self.state / 'cluster.json'
        original_state = state_file.read_text()
        original_files = {p: p.read_text() for p in self.credentials.glob('*.env')}
        for secret, key, filename in (
            ('app-secrets', 'MYSQL_PASSWORD', 'app.env'),
            ('database-secrets', 'MYSQL_ROOT_PASSWORD', 'database.env'),
        ):
            for missing in ('secret', 'key', 'empty'):
                with self.subTest(secret=secret, missing=missing):
                    state = json.loads(original_state)
                    if missing == 'secret':
                        del state['secrets'][secret]
                    elif missing == 'key':
                        del state['secrets'][secret][key]
                    else:
                        state['secrets'][secret][key] = ''
                    state_file.write_text(json.dumps(state))
                    for path, content in original_files.items():
                        path.write_text(content)
                    path = self.credentials / filename
                    path.write_text('\n'.join(
                        key + '=' + 'b'*48 if line.startswith(key + '=') else line
                        for line in path.read_text().splitlines()) + '\n')
                    (self.state / 'calls.jsonl').unlink()
                    result = self.run_start('--no-port-forward', success=False)
                    self.assertIn('元のSecretを復元', result.stderr)
                    self.assertNotIn('changed-password', result.stdout + result.stderr)
                    self.assert_no_build()
                    self.assertFalse(any('apply' in call for call in self.calls()))
                    self.assertEqual(json.loads(state_file.read_text()), state)

    def test_empty_namespace_allows_initial_secret_creation(self):
        (self.state / 'cluster.json').write_text(json.dumps(
            {'namespace': True, 'secrets': {}, 'pvc': False}))
        self.run_start('--no-port-forward')
        state = json.loads((self.state / 'cluster.json').read_text())
        self.assertTrue(state['pvc'])
        self.assertEqual(set(state['secrets']), {'app-secrets', 'database-secrets'})

    def test_multiple_nodes_are_rejected(self):
        result = self.run_start('--no-port-forward', success=False, MULTI_NODE='1')
        self.assertIn('単一ノードK3s専用', result.stderr)
        self.assert_no_build()
        self.assertFalse((self.credentials / 'app.env').exists())

    def test_missing_storage_is_rejected(self):
        result = self.run_start('--no-port-forward', success=False, NO_STORAGE='1')
        self.assertIn('既定のStorageClass', result.stderr)
        self.assert_no_build()

    def test_busy_port_is_rejected(self):
        result = self.run_start(success=False, BUSY_PORT='1')
        self.assertIn('使用中', result.stderr)
        self.assert_no_build()

    def test_build_failure_does_not_apply_resources(self):
        self.run_start('--no-port-forward', success=False, BUILD_FAIL='1')
        self.assertTrue(any(c[:2] == ['docker', 'build'] for c in self.calls()))
        self.assertFalse(any('apply' in c for c in self.calls()))
        self.assertFalse(list(self.credentials.glob('run.*')))

    def test_installer_option_uses_mock_and_disables_public_ingress(self):
        if shutil.which('k3s'):
            self.skipTest('A real k3s is on PATH; do not exercise missing-k3s detection.')
        (self.bin / 'k3s').unlink()
        self.run_start('--install-k3s', '--no-port-forward', MOCK_INSTALL='1')
        args = (self.state / 'install-args').read_text().splitlines()
        self.assertEqual(args, ['server', '--disable=traefik', '--disable=servicelb'])
        self.assertEqual(sum(c[0] == 'curl' for c in self.calls()), 1)

    def test_builds_both_images_from_repository_root(self):
        self.run_start('--no-port-forward', OPERATOR_CONTACT='検証用の運営者')
        builds = [c for c in self.calls() if c[:2] == ['docker', 'build']]
        self.assertEqual(len(builds), 2)
        for call, name in zip(builds, ('backend', 'frontend')):
            self.assertEqual(call[-1], str(self.repo))
            self.assertIn(str(self.repo / name / 'Dockerfile'), call)
            self.assertIn('VITE_OPERATOR_CONTACT=検証用の運営者', call)

    def test_platform_export_is_used_when_supported(self):
        self.run_start('--no-port-forward', PLATFORM_SAVE='1')
        save = next(c for c in self.calls() if c[:2] == ['docker', 'save'])
        self.assertEqual(save[2:4], ['--platform', 'linux/amd64'])

    def test_invalid_or_shell_values_stop_without_execution(self):
        self.run_start('--no-port-forward')
        app = self.credentials / 'app.env'
        original = app.read_text()
        for bad in ('short', '"' + 'a'*64 + '"', '$(touch ' + str(self.root / 'injected') + ')'):
            with self.subTest(value=bad):
                app.write_text(original.replace(original.splitlines()[0], 'MYSQL_PASSWORD=' + bad))
                (self.state / 'calls.jsonl').unlink()
                self.run_start('--no-port-forward', success=False)
                self.assert_no_build()
                self.assertFalse((self.root / 'injected').exists())
        app.write_text(original + 'MYSQL_PASSWORD=' + 'a'*48 + '\n')
        self.run_start('--no-port-forward', success=False)
        self.assert_no_build()

    def test_invalid_arguments_and_help_do_not_contact_cluster(self):
        self.run_start('--port', '0', success=False)
        self.run_start('--unknown', success=False)
        self.run_start('--port', success=False)
        self.run_start('--help')
        self.assertEqual(self.calls(), [])

if __name__ == '__main__':
    unittest.main(verbosity=2)

