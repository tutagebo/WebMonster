#!/usr/bin/env python3
"""Run: python3 res/main/loadtest/tests/test_monitor.py (no cluster required)."""
import importlib.util
import json
import os
from pathlib import Path
import signal
import shutil
import subprocess
import tempfile
import time
import unittest
import uuid

SOURCE = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("monitor", SOURCE/"monitor.py")
monitor = importlib.util.module_from_spec(spec)
spec.loader.exec_module(monitor)

MOCK = r'''#!/usr/bin/env python3
from datetime import datetime, timezone
import json, os, pathlib, signal, sys, time
name=pathlib.Path(sys.argv[0]).name
args=sys.argv[1:]
state=pathlib.Path(os.environ['MOCK_STATE'])
with (state/'calls.jsonl').open('a') as f:
    f.write(json.dumps([name,*args])+'\n')
secret='DO_NOT_ARCHIVE_PASSWORD'
def out(value): print(json.dumps(value))
def stamp():
    return '2000-01-01T00:00:00Z' if os.environ.get('STALE_METRICS') else datetime.now(timezone.utc).isoformat()
if name=='k6':
    (state/'k6-started').touch()
    time.sleep(float(os.environ.get('MOCK_DURATION','1.2')))
    pathlib.Path(os.environ['SUMMARY_JSON']).write_text(json.dumps({'passed':True,'configuration':{'rate':10}}))
    sys.exit(int(os.environ.get('MOCK_K6_EXIT','0')))
if name=='kubectl':
    if '--raw' in args:
        if os.environ.get('METRICS_FAIL'): sys.exit(1)
        calls=sum(1 for line in (state/'calls.jsonl').read_text().splitlines() if '--raw' in json.loads(line))
        if os.environ.get('METRICS_FAIL_LATER') and calls>2: sys.exit(1)
        row={'metadata':{'name':'api-abc'},'timestamp':stamp(),'window':'15s',
             'containers':[{'name':'api','usage':{'cpu':'125000000n','memory':'32Mi'}}]}
        if args[-1].endswith('/nodes'):
            row={'metadata':{'name':'node1'},'timestamp':stamp(),'window':'15s',
                 'usage':{'cpu':'500m','memory':'1Gi'}}
        out({'items':[row]})
    elif 'nodes' in args:
        out({'items':[{'metadata':{'name':'node1'},'status':{'capacity':{'cpu':'8','memory':'16Gi'},
             'allocatable':{'cpu':'7800m','memory':'15Gi'},'nodeInfo':{'kubeletVersion':'v1.35.0'}}}]})
    else:
        container={'name':'api','image':'powerid-api:test',
            'resources':{'requests':{'cpu':'100m','memory':'128Mi'},'limits':{'cpu':'1','memory':'256Mi'}},
            'env':[{'name':'MYSQL_PASSWORD','value':secret}]}
        out({'items':[
            {'kind':'Deployment','metadata':{'name':'api','annotations':{'private':secret}},
             'spec':{'replicas':1,'template':{'spec':{'containers':[container]}}}},
            {'kind':'Pod','metadata':{'name':'api-abc','uid':'pod-uid'},
             'spec':{'nodeName':'node1','containers':[container]},
             'status':{'phase':'Running','qosClass':'Burstable','containerStatuses':[
                 {'name':'api','restartCount':0,'ready':True,'imageID':'sha256:demo'}]}}]})
elif name=='docker':
    if args[0]=='compose':
        if os.environ.get('COMPOSE_FAIL'): sys.exit(1)
        out({'name':'demo-project','services':{'api':{'environment':{'MYSQL_PASSWORD':secret},
             'cpus':'0.5','mem_limit':'256m','deploy':{'replicas':1,'resources':{'limits':{'cpus':'0.5'}}}}}})
    elif args[0]=='ps':
        if not os.environ.get('NO_CONTAINERS'): print('abcdef123456')
    elif args[0]=='inspect':
        out([{'Id':'abcdef1234567890','Name':'/demo-api-1','Image':'sha256:demo',
              'Config':{'Image':'powerid-api:test','Env':['MYSQL_PASSWORD='+secret],
                        'Labels':{'com.docker.compose.service':'api','private':secret}},
              'HostConfig':{'Memory':268435456,'NanoCpus':500000000,'CpuShares':1024},
              'State':{'StartedAt':'2026-12-01T00:00:00Z'},'RestartCount':0}])
    elif args[0]=='info':
        out({'NCPU':8,'MemTotal':17179869184,'ServerVersion':'29.0','HTTPProxy':secret})
    elif args[0]=='stats':
        out({'ID':'abcdef123456','Name':'demo-api-1','CPUPerc':'25.00%',
             'MemUsage':'32MiB / 256MiB','MemPerc':'12.5%'})
    else: sys.exit(3)
else: sys.exit(4)
'''

class UnitTests(unittest.TestCase):
    def test_quantities_and_docker_memory(self):
        for raw, value in [('125000000n',.125),('500m',.5),('250u',.00025),('2',2),
                           ('32Mi',33554432),('1Gi',1073741824),('1e3',1000)]:
            self.assertEqual(monitor.number(raw),value)
        self.assertEqual(monitor.docker_bytes('32MiB'),33554432)
        self.assertEqual(monitor.docker_bytes('2.5kB'),2500)

    def test_aggregation_excludes_stale_and_repeated_kubernetes_samples(self):
        def sample(stamp, cpu, phase='load'):
            return {'phase':phase,'sampledAt':stamp,'host':{'cpuCores':.5,'memoryUsedBytes':123},
                    'target':{'containers':[{'id':'p/api','usageTimestamp':stamp,
                               'cpuCores':cpu,'memoryBytes':100}],'nodes':[]}}
        rows=[sample('2026-12-01T00:00:00Z',9,'baseline'),
              sample('2026-12-01T00:00:00Z',9),
              sample('2026-12-01T00:00:02Z',1),sample('2026-12-01T00:00:02Z',1),
              sample('2026-12-01T00:00:03Z',3)]
        result=monitor.aggregate(rows,'2026-12-01T00:00:01+00:00')['container/p/api']['cpuCores']
        self.assertEqual(result,{'samples':2,'mean':2,'max':3})


class RecordingFixture:
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory(prefix='powerid-monitor-test-')
        self.addCleanup(self.temp.cleanup)
        self.root=Path(self.temp.name)
        self.repo=self.root/'repository with spaces'
        self.script=self.repo/'res/main/loadtest'
        self.script.mkdir(parents=True)
        for name in ('run.sh','monitor.py','load.ts'):
            shutil.copyfile(SOURCE/name,self.script/name)
        (self.repo/'compose.yaml').write_text('name: demo-project\nservices: {}\n')
        self.bin=self.root/'bin'
        self.bin.mkdir()
        self.state=self.root/'state'
        self.state.mkdir()
        for name in ('k6','kubectl','docker'):
            p=self.bin/name
            p.write_text(MOCK)
            p.chmod(0o755)
        self.env=dict(os.environ,PATH=str(self.bin)+os.pathsep+os.environ['PATH'],
                      MOCK_STATE=str(self.state),RESOURCE_KUBECTL=str(self.bin/'kubectl'),
                      RESOURCE_INTERVAL='1',RESOURCE_COMPOSE_PROJECT='demo-project')
        for name in ('RESOURCE_TARGET','MOCK_K6_EXIT','METRICS_FAIL','METRICS_FAIL_LATER',
                     'STALE_METRICS','NO_CONTAINERS'):
            self.env.pop(name,None)

    def run_load(self,target='k8s',**extra):
        result=subprocess.run(['bash',str(self.script/'run.sh')],cwd='/',env=dict(self.env,RESOURCE_TARGET=target,**extra),
                              capture_output=True,text=True,timeout=20)
        return result

    def reports(self):
        result=self.repo/'res/main/.local/loadtest'
        resource=next(result.glob('*.resources.json'))
        samples=next(result.glob('*.samples.jsonl'))
        summary=next(p for p in result.glob('*.json') if not p.name.endswith('.resources.json'))
        return json.loads(resource.read_text()),json.loads(summary.read_text()),samples

    def assert_no_secrets(self):
        for path in (self.repo/'res/main/.local/loadtest').glob('*'):
            self.assertNotIn('DO_NOT_ARCHIVE_PASSWORD',path.read_text())
            self.assertEqual(path.stat().st_mode & 0o777,0o600)

class RecordingTests(RecordingFixture, unittest.TestCase):
    def test_k8s_usage_limits_link_and_redaction(self):
        result=self.run_load()
        self.assertEqual(result.returncode,0,result.stdout+result.stderr)
        resource,summary,samples=self.reports()
        self.assertEqual(resource['status'],'complete')
        self.assertEqual(summary['resourceRecording']['target'],'k8s')
        container=resource['allocationStart']['workloads'][0]['containers'][0]
        self.assertEqual(container['normalized']['requests']['cpu'],.1)
        self.assertEqual(container['normalized']['limits']['memory'],268435456)
        self.assertIn('container/api-abc/api',resource['aggregates'])
        self.assertGreater(resource['loadSamples'],0)
        self.assertGreater(len(samples.read_text().splitlines()),1)
        self.assert_no_secrets()

    def test_compose_usage_effective_and_declared_limits(self):
        result=self.run_load('compose')
        self.assertEqual(result.returncode,0,result.stdout+result.stderr)
        resource,summary,_=self.reports()
        c=resource['allocationStart']['containers'][0]
        self.assertEqual(c['effectiveCpuLimitCores'],.5)
        self.assertEqual(c['effectiveMemoryLimitBytes'],268435456)
        self.assertEqual(resource['allocationStart']['declaredServiceResources']['api']['cpus'],'0.5')
        self.assertEqual(resource['aggregates']['container/abcdef123456']['cpuCores']['mean'],.25)
        self.assert_no_secrets()

    def test_preflight_failure_prevents_load(self):
        result=self.run_load(METRICS_FAIL='1')
        self.assertEqual(result.returncode,2,result.stdout+result.stderr)
        self.assertFalse((self.state/'k6-started').exists())
        report=json.loads(next((self.repo/'res/main/.local/loadtest').glob('*.resources.json')).read_text())
        self.assertEqual(report['status'],'failed')

    def test_sampling_failure_marks_partial_and_returns_nonzero(self):
        result=self.run_load(METRICS_FAIL_LATER='1')
        self.assertEqual(result.returncode,2,result.stdout+result.stderr)
        resource,summary,_=self.reports()
        self.assertEqual(resource['status'],'partial')
        self.assertEqual(summary['resourceRecording']['status'],'partial')

    def test_stale_metrics_are_not_reported_as_load_usage(self):
        result=self.run_load(STALE_METRICS='1')
        self.assertEqual(result.returncode,2,result.stdout+result.stderr)
        resource,_,_=self.reports()
        self.assertEqual(resource['status'],'partial')
        self.assertNotIn('container/api-abc/api',resource['aggregates'])

    def test_k6_threshold_exit_code_is_preserved(self):
        result=self.run_load('compose',MOCK_K6_EXIT='99')
        self.assertEqual(result.returncode,99,result.stdout+result.stderr)
        self.assertEqual(self.reports()[0]['k6ExitCode'],99)

    def test_no_monitoring_preserves_old_runner(self):
        result=self.run_load('none')
        self.assertEqual(result.returncode,0,result.stdout+result.stderr)
        self.assertFalse(list((self.repo/'res/main/.local/loadtest').glob('*.resources.json')))

    def test_no_containers_prevents_load(self):
        result=self.run_load('compose',NO_CONTAINERS='1')
        self.assertEqual(result.returncode,2,result.stdout+result.stderr)
        self.assertFalse((self.state/'k6-started').exists())

    def test_interrupt_stops_k6_and_writes_recording(self):
        process=subprocess.Popen(['bash',str(self.script/'run.sh')],cwd='/',
            env=dict(self.env,RESOURCE_TARGET='compose',MOCK_DURATION='60'),
            stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,start_new_session=True)
        self.addCleanup(lambda: process.poll() is None and os.killpg(process.pid,signal.SIGKILL))
        deadline=time.monotonic()+5
        while not (self.state/'k6-started').exists() and time.monotonic()<deadline:
            time.sleep(.02)
        self.assertTrue((self.state/'k6-started').exists())
        # Terminal Ctrl+C reaches the shell and collector; the collector forwards it to k6.
        os.killpg(process.pid,signal.SIGINT)
        stdout,stderr=process.communicate(timeout=10)
        self.assertEqual(process.returncode,130,stdout+stderr)
        self.assertTrue(list((self.repo/'res/main/.local/loadtest').glob('*.resources.json')))

@unittest.skipUnless(os.environ.get("POWERID_MONITOR_DOCKER_TEST") == "1",
                     "Set POWERID_MONITOR_DOCKER_TEST=1 to exercise real Docker")
class DockerIntegrationTests(RecordingFixture, unittest.TestCase):
    # Reuse fixture setup, not the mock-only test methods.
    def test_real_container_limits_and_stats(self):
        docker=shutil.which("docker")
        self.assertIsNotNone(docker)
        project="powerid-monitor-test-"+uuid.uuid4().hex[:10]
        container=project+"-api"
        subprocess.run([docker,"run","-d","--name",container,"--network=none",
                        "--tmpfs","/var/lib/mysql","--cpus","0.5","--memory","64m",
                        "--label","com.docker.compose.project="+project,
                        "--label","com.docker.compose.service=api",
                        "--entrypoint","sh","mysql:8.4.13","-c","sleep 60"],
                        check=True,capture_output=True,text=True)
        self.addCleanup(subprocess.run,[docker,"rm","-f",container],capture_output=True)
        compose=self.repo/"compose.yaml"
        compose.write_text("name: "+project+"\nservices:\n  api:\n    image: mysql:8.4.13\n"
                           "    cpus: 0.5\n    mem_limit: 64m\n")
        result=self.run_load("compose",RESOURCE_DOCKER=docker,
                             RESOURCE_COMPOSE_PROJECT=project,MOCK_DURATION="2.2")
        self.assertEqual(result.returncode,0,result.stdout+result.stderr)
        resource,summary,samples=self.reports()
        actual=resource["allocationStart"]["containers"][0]
        self.assertEqual(actual["effectiveCpuLimitCores"],.5)
        self.assertEqual(actual["effectiveMemoryLimitBytes"],64*2**20)
        self.assertEqual(resource["status"],"complete")
        self.assertTrue(any(k.startswith("container/") for k in resource["aggregates"]))
        self.assert_no_secrets()

if __name__=='__main__':
    unittest.main(verbosity=2)

