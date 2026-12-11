"""Validate rendered connection/security contracts with real Kustomize (PyYAML required)."""
import os
from pathlib import Path
import shutil
import subprocess
import unittest
import yaml

MAIN = Path(__file__).resolve().parents[1]
KUBECTL = os.environ.get('MICHICA_TEST_KUBECTL') or shutil.which('kubectl')

@unittest.skipUnless(KUBECTL, 'kubectl is required for real Kustomize validation')
class ManifestTests(unittest.TestCase):
    def render(self, overlay):
        text = subprocess.check_output([KUBECTL, 'kustomize', str(MAIN / 'k8s/overlays' / overlay)], text=True)
        return {(v['kind'], v['metadata']['name']): v for v in yaml.safe_load_all(text)}

    def test_local_and_production_connections_and_secrets(self):
        for overlay, namespace in [('local', 'michica-local'), ('production', 'michica')]:
            with self.subTest(overlay=overlay):
                docs = self.render(overlay)
                for (kind, _), v in docs.items():
                    if kind != 'Namespace':
                        self.assertEqual(v['metadata']['namespace'], namespace)
                api = docs['Deployment', 'api']['spec']['template']['spec']
                frontend = docs['Deployment', 'frontend']['spec']['template']['spec']
                self.assertEqual(api['containers'][0]['ports'][0]['containerPort'], 8081)
                self.assertEqual(docs['Service', 'backend']['spec']['ports'][0]['port'], 8081)
                self.assertEqual(docs['Service', 'frontend']['spec']['type'], 'ClusterIP')
                self.assertEqual(frontend['containers'][0]['ports'][0]['containerPort'], 8080)
                self.assertTrue(frontend['securityContext']['runAsNonRoot'])
                self.assertEqual(frontend['containers'][0]['securityContext']['capabilities']['drop'], ['ALL'])
                self.assertNotIn('envFrom', frontend['containers'][0])
                container = api['containers'][0]
                env = {v['name']: v for v in container['env']}
                self.assertEqual(env['MYSQL_PASSWORD']['valueFrom']['secretKeyRef']['name'], 'app-secrets')
                self.assertEqual(env['RATE_LIMIT_SECRET']['valueFrom']['secretKeyRef']['name'], 'app-secrets')
                self.assertIn('$(MYSQL_PASSWORD)@tcp(db:3306)', env['DATABASE_DSN']['value'])
                self.assertNotIn('MYSQL_ROOT_PASSWORD', env)
                self.assertEqual(container['readinessProbe']['httpGet']['path'], '/api/health')
                self.assertIn('tcpSocket', container['livenessProbe'])
                for probe in ('startupProbe', 'readinessProbe', 'livenessProbe'):
                    self.assertEqual(frontend['containers'][0][probe]['httpGet']['path'], '/nginx-health')
                self.assertEqual(docs['StatefulSet', 'db']['spec']['persistentVolumeClaimRetentionPolicy'],
                                 {'whenDeleted': 'Retain', 'whenScaled': 'Retain'})
                for name in ('frontend-to-api', 'api-from-frontend'):
                    policy = docs['NetworkPolicy', name]['spec']
                    rules = policy.get('ingress', policy.get('egress'))
                    self.assertEqual(rules[0]['ports'][0]['port'], 8081)
                self.assertNotIn(('NetworkPolicy', 'api-to-https'), docs)
                ingress = docs.get(('Ingress', 'frontend'))
                if overlay == 'local':
                    self.assertIsNone(ingress)
                else:
                    self.assertEqual(ingress['spec']['tls'][0]['hosts'], ['michica.example.com'])
                    policy = docs['NetworkPolicy', 'frontend-from-ingress']['spec']['ingress'][0]
                    self.assertEqual(policy['ports'][0]['port'], 8080)
                    self.assertEqual(policy['from'][0]['podSelector']['matchLabels'],
                                     {'app.kubernetes.io/name': 'traefik'})
                config = next(v['data'] for (kind, name), v in docs.items()
                              if kind == 'ConfigMap' and name.startswith('app-config-'))
                self.assertEqual(config['STOCK_LIMIT'], '4')
                self.assertEqual(config['RECOVERY_HOURS'], '4')
                self.assertEqual(config['COOKIE_SECURE'], str(overlay == 'production').lower())

if __name__ == '__main__':
    unittest.main(verbosity=2)
