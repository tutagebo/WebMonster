#!/usr/bin/env python3
"""Real k6 against a local HTTP fixture; no running application or DB is touched.

Use installed k6, or set POWERID_K6_IMAGE=grafana/k6:2.4.0 for Docker.
"""
from collections import Counter
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import threading
import unittest

SOURCE = Path(__file__).resolve().parents[1]
ROOT = SOURCE.parents[2]


class LoadTests(unittest.TestCase):
    def setUp(self):
        if not os.environ.get("POWERID_K6_IMAGE") and not shutil.which("k6"):
            self.skipTest("k6 or POWERID_K6_IMAGE is required")
        self.temp = tempfile.TemporaryDirectory(prefix="powerid-load-test-")
        self.addCleanup(self.temp.cleanup)
        self.folder = Path(self.temp.name)
        self.tokens = [f"{index:064x}" for index in range(1, 8)]
        self.requests = []
        self.error_mode = False
        case = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                cookie = self.headers.get("Cookie", "")
                case.requests.append((self.path, cookie))
                status, body = 200, []
                if case.error_mode:
                    status = [429, 409, 500, 200, 302][(len(case.requests)-1) % 5]
                    body = {}  # Deliberately invalid even with HTTP 200.
                elif self.path == "/":
                    body = "<!doctype html><html></html>"
                elif self.path.startswith("/api/v1/attendances/") or self.path.startswith("/api/v1/workouts/"):
                    if cookie not in [f"binbin_session={token}" for token in case.tokens]:
                        status = 401
                    elif self.path.endswith("attendances/me/summary"):
                        body = {"totalDays": 5}
                    elif self.path.endswith("workouts/me/summary"):
                        body = {"recordCount": 10, "exercises": []}
                    else:
                        body = [{"id": 1}]
                self.send_response(status)
                self.send_header("Content-Type", "text/html" if isinstance(body, str) else "application/json")
                self.end_headers()
                self.wfile.write((body if isinstance(body, str) else json.dumps(body)).encode())

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.addCleanup(self.server.server_close)
        self.addCleanup(self.server.shutdown)
        self.manifest = {"schemaVersion": 1,
                         "dataset": {"users": 7, "days": 5, "events": 3, "seed": 42,
                                     "baseDate": "2026-01-15", "generatorVersion": "v2", "recordCount": 180},
                         "expiresAt": (datetime.now(timezone.utc) + timedelta(hours=1)).isoformat(),
                         "accounts": [{"email": f"demo{i+1:05d}@example.test", "token": t}
                                      for i, t in enumerate(self.tokens)]}
        self.manifest_path = self.folder / "sessions.json"
        self.manifest_path.write_text(json.dumps(self.manifest))

    def run_k6(self, workload, sessions=True):
        env = {"BASE_URL": f"http://127.0.0.1:{self.server.server_port}", "WORKLOAD": workload,
               "RATE": "14", "DURATION": "2s", "PRE_ALLOCATED_VUS": "4", "MAX_VUS": "20",
               "SUMMARY_JSON": str(self.folder / "summary.json"), "REPEAT_INDEX": "2", "REPEAT_COUNT": "3"}
        if sessions:
            env["SESSIONS_FILE"] = str(self.manifest_path)
        image = os.environ.get("POWERID_K6_IMAGE")
        if image:
            command = ["docker", "run", "--rm", "--network=host", "--user", f"{os.getuid()}:{os.getgid()}",
                       "-v", f"{ROOT}:{ROOT}:ro", "-v", f"{self.folder}:{self.folder}", "-w", str(ROOT)]
            for key, value in env.items():
                command += ["-e", f"{key}={value}"]
            command += [image, "run", str(SOURCE / "load.ts")]
            result = subprocess.run(command, text=True, capture_output=True, timeout=40)
        else:
            clean_env = {key: value for key, value in os.environ.items()
                         if key not in ("SESSIONS_FILE", "RESOURCE_TARGET")}
            result = subprocess.run(["k6", "run", str(SOURCE / "load.ts")], env=dict(clean_env, **env),
                                    text=True, capture_output=True, timeout=40)
        return result

    def test_history_rotation_metrics_and_private_result(self):
        result = self.run_k6("history")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        summary = json.loads((self.folder / "summary.json").read_text())
        self.assertTrue(summary["passed"])
        self.assertEqual(summary["configuration"]["dataset"], self.manifest["dataset"])
        self.assertEqual(summary["configuration"]["repeatIndex"], 2)
        self.assertEqual(summary["summary"]["metrics"]["request_errors"]["values"]["rate"], 0)
        counts = Counter(cookie for _, cookie in self.requests)
        self.assertEqual(len(counts), 7)
        self.assertLessEqual(max(counts.values()) - min(counts.values()), 1)
        self.assertEqual(len({path.split("?")[0] for path, _ in self.requests}), 4)
        for metric in summary["summary"]["metrics"]:
            if metric.startswith("http_req_duration{"):
                self.assertIn("avg", summary["summary"]["metrics"][metric]["values"])
                self.assertIn("p(95)", summary["summary"]["metrics"][metric]["values"])
        for token in self.tokens:
            self.assertNotIn(token, json.dumps(summary) + result.stdout + result.stderr)
        self.assertIn("avg=", result.stdout)

    def test_public_workload_needs_no_credentials(self):
        result = self.run_k6("mixed", sessions=False)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertTrue(all(cookie == "" for _, cookie in self.requests))

    def test_http_and_body_errors_are_counted_separately(self):
        self.error_mode = True
        result = self.run_k6("events", sessions=False)
        self.assertEqual(result.returncode, 99, result.stdout + result.stderr)
        summary = json.loads((self.folder / "summary.json").read_text())
        self.assertFalse(summary["passed"])
        metrics = summary["summary"]["metrics"]
        self.assertEqual(metrics["request_errors"]["values"]["rate"], 1)
        for name in ("responses_429", "responses_other_4xx", "responses_5xx", "response_body_errors"):
            self.assertGreater(metrics[name]["values"]["count"], 0)

    def test_expired_and_missing_sessions_stop_before_requests(self):
        result = self.run_k6("history", sessions=False)
        self.assertNotEqual(result.returncode, 0)
        self.manifest["expiresAt"] = "2000-01-01T00:00:00Z"
        self.manifest_path.write_text(json.dumps(self.manifest))
        result = self.run_k6("history")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.requests, [])


class RepeatTests(unittest.TestCase):
    def test_three_runs_and_stop_on_failure(self):
        with tempfile.TemporaryDirectory(prefix="powerid-repeat-test-") as temp:
            folder = Path(temp)
            script = folder / "res/main/loadtest"
            script.mkdir(parents=True)
            for name in ("run.sh", "repeat.sh", "load.ts"):
                shutil.copyfile(SOURCE / name, script / name)
            k6 = folder / "fake-k6"
            k6.write_text("#!/usr/bin/env python3\nimport json,os,sys\n"
                          "with open(os.environ['SUMMARY_JSON'],'w') as f: json.dump({'index':os.environ['REPEAT_INDEX']},f)\n"
                          "sys.exit(7 if os.environ.get('FAIL_AT')==os.environ['REPEAT_INDEX'] else 0)\n")
            k6.chmod(0o755)
            env = dict(os.environ, K6_BIN=str(k6), RESOURCE_TARGET="none", REPEATS="3")
            result = subprocess.run(["bash", str(script / "repeat.sh")], env=env, text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            outputs = list((folder / "res/main/.local/loadtest").glob("*.json"))
            self.assertEqual(sorted(json.loads(p.read_text())["index"] for p in outputs), ["1", "2", "3"])
            result = subprocess.run(["bash", str(script / "repeat.sh")], env=dict(env, FAIL_AT="2"), text=True, capture_output=True)
            self.assertEqual(result.returncode, 7, result.stderr)
            self.assertNotIn("repeat 3/3", result.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
