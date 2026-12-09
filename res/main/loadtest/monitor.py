#!/usr/bin/env python3
"""Record resource usage around k6. Python standard library only."""
import argparse
from datetime import datetime, timezone
import json
import math
import os
from pathlib import Path
import re
import shlex
import shutil
import signal
import subprocess
import sys
import threading
import time


def now():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def number(value):
    """Kubernetes resource quantity, converted to cores or bytes."""
    match = re.fullmatch(r"([+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?)([a-zA-Z]*)", str(value))
    if not match:
        raise ValueError("invalid resource quantity")
    factors = {"": 1, "n": 1e-9, "u": 1e-6, "m": 1e-3,
               "k": 1e3, "K": 1e3, "M": 1e6, "G": 1e9, "T": 1e12, "P": 1e15, "E": 1e18,
               "Ki": 2**10, "Mi": 2**20, "Gi": 2**30, "Ti": 2**40, "Pi": 2**50, "Ei": 2**60}
    result = float(match[1]) * factors[match[2]]
    if not math.isfinite(result):
        raise ValueError("non-finite resource quantity")
    return result


def docker_bytes(value):
    match = re.fullmatch(r"\s*([\d.]+)\s*([kMGTPE]?i?B)\s*", value)
    if not match:
        raise ValueError("invalid Docker memory quantity")
    unit = match[2]
    return float(match[1]) * (1 if unit == "B" else
                            (1024 if "i" in unit else 1000) ** ("kMGTPE".index(unit[0]) + 1))


def command(label, args, json_output=True):
    try:
        result = subprocess.run(args, capture_output=True, text=True, timeout=15)
    except (OSError, subprocess.TimeoutExpired) as error:
        # Do not echo command arguments, stdout or stderr: they may contain credentials.
        raise RuntimeError(f"{label}: {type(error).__name__}") from None
    if result.returncode:
        raise RuntimeError(f"{label}: command exited {result.returncode}; check access/tool availability")
    if not json_output:
        return result.stdout
    try:
        return json.loads(result.stdout)
    except ValueError:
        raise RuntimeError(f"{label}: invalid JSON response") from None


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def resources(container):
    # Strict allowlist: never archive env, envFrom, annotations or full manifests.
    raw = container.get("resources", {})
    normalized = {}
    for mode in ("requests", "limits"):
        normalized[mode] = {key: number(raw[mode][key]) for key in ("cpu", "memory")
                            if key in raw.get(mode, {})}
    return {"name": container["name"], "image": container.get("image"),
            "resources": raw, "normalized": normalized}


class Host:
    """The load-generator's Linux /proc view, not necessarily the target machine."""
    def __init__(self):
        self.previous = None
        self.cpus = os.cpu_count() or 1

    def settings(self):
        info = Path("/proc/cpuinfo").read_text()
        model = next((line.split(":", 1)[1].strip() for line in info.splitlines()
                      if line.startswith("model name")), None)
        return {"scope": "loadGeneratorHost", "hostname": os.uname().nodename,
                "logicalCpus": self.cpus, "cpuModel": model,
                "affinityCpus": sorted(os.sched_getaffinity(0)),
                "memoryTotalBytes": self.sample()["memoryTotalBytes"]}

    def sample(self):
        ticks = list(map(int, Path("/proc/stat").read_text().splitlines()[0].split()[1:9]))
        total, idle, iowait = sum(ticks), ticks[3] + ticks[4], ticks[4]
        cpu = wait = None
        if self.previous:
            old_total, old_idle, old_wait = self.previous
            elapsed = total - old_total
            if elapsed > 0:
                cpu = 100 * (1 - (idle - old_idle) / elapsed)
                wait = 100 * (iowait - old_wait) / elapsed
        self.previous = total, idle, iowait
        mem = {}
        for line in Path("/proc/meminfo").read_text().splitlines():
            key, value = line.split(":", 1)
            mem[key] = int(value.split()[0]) * 1024
        return {"cpuPercentOfMachine": cpu, "cpuCores": None if cpu is None else cpu / 100 * self.cpus,
                "iowaitPercentOfMachine": wait, "memoryTotalBytes": mem["MemTotal"],
                "memoryAvailableBytes": mem["MemAvailable"],
                "memoryUsedBytes": mem["MemTotal"] - mem["MemAvailable"],
                "swapUsedBytes": mem["SwapTotal"] - mem["SwapFree"]}


class Kubernetes:
    def __init__(self):
        custom = os.environ.get("RESOURCE_KUBECTL")
        if custom:
            self.cli = shlex.split(custom)
        elif shutil.which("k3s"):
            self.cli = ([] if os.geteuid() == 0 else ["sudo", "-n"]) + [
                "k3s", "kubectl", "--kubeconfig", "/etc/rancher/k3s/k3s.yaml",
                "--server", "https://127.0.0.1:6443"]
        else:
            self.cli = ["kubectl"]
        if not self.cli:
            raise ValueError("RESOURCE_KUBECTL is empty")
        self.namespace = os.environ.get("RESOURCE_NAMESPACE", "powerid-local")
        if not re.fullmatch(r"[a-z0-9]([-a-z0-9]*[a-z0-9])?", self.namespace):
            raise ValueError("invalid RESOURCE_NAMESPACE")
        self.nodes = set()

    def snapshot(self):
        result = command("Kubernetes workloads", self.cli + [
            "-n", self.namespace, "get", "deployments,statefulsets,pods", "-o", "json"])
        workloads, pods = [], []
        for item in result["items"]:
            spec, meta = item["spec"], item["metadata"]
            if item["kind"] == "Pod":
                statuses = item.get("status", {}).get("containerStatuses", [])
                pods.append({"name": meta["name"], "uid": meta["uid"], "node": spec.get("nodeName"),
                             "phase": item.get("status", {}).get("phase"),
                             "qosClass": item.get("status", {}).get("qosClass"),
                             "podResources": spec.get("resources", {}),
                             "containers": [resources(c) for c in spec.get("containers", [])],
                             "initContainers": [resources(c) for c in spec.get("initContainers", [])],
                             "status": [{k: c.get(k) for k in (
                                 "name", "imageID", "containerID", "restartCount", "ready",
                                 "allocatedResources", "resources")} for c in statuses]})
            else:
                podspec = spec["template"]["spec"]
                workloads.append({"kind": item["kind"], "name": meta["name"],
                                  "replicas": spec.get("replicas", 1),
                                  "containers": [resources(c) for c in podspec.get("containers", [])],
                                  "initContainers": [resources(c) for c in podspec.get("initContainers", [])],
                                  "volumeClaims": [{"name": c["metadata"]["name"],
                                      "storageClassName": c["spec"].get("storageClassName"),
                                      "resources": c["spec"].get("resources", {})}
                                      for c in spec.get("volumeClaimTemplates", [])]})
        self.nodes = {p["node"] for p in pods if p["node"]}
        if not pods:
            raise RuntimeError("Kubernetes: no pods found in the selected namespace")
        nodes = command("Kubernetes nodes", self.cli + ["get", "nodes", "-o", "json"])
        return {"namespace": self.namespace, "workloads": workloads, "pods": pods,
                "nodes": [{"name": n["metadata"]["name"], "capacity": n["status"].get("capacity"),
                           "allocatable": n["status"].get("allocatable"),
                           "system": n["status"].get("nodeInfo")}
                          for n in nodes["items"] if n["metadata"]["name"] in self.nodes]}

    def sample(self):
        base = "/apis/metrics.k8s.io/v1beta1"
        pods = command("Kubernetes pod Metrics API", self.cli + [
            "get", "--raw", f"{base}/namespaces/{self.namespace}/pods"])
        nodes = command("Kubernetes node Metrics API", self.cli + ["get", "--raw", base + "/nodes"])
        containers = []
        for pod in pods["items"]:
            for c in pod["containers"]:
                containers.append({"id": pod["metadata"]["name"] + "/" + c["name"],
                                   "pod": pod["metadata"]["name"], "container": c["name"],
                                   "usageTimestamp": pod["timestamp"], "window": pod["window"],
                                   "cpuCores": number(c["usage"]["cpu"]),
                                   "memoryBytes": number(c["usage"]["memory"])})
        if not containers:
            raise RuntimeError("Kubernetes Metrics API: no container metrics; check metrics-server")
        node_usage = [{"id": n["metadata"]["name"], "usageTimestamp": n["timestamp"],
                       "window": n["window"], "cpuCores": number(n["usage"]["cpu"]),
                       "memoryBytes": number(n["usage"]["memory"])}
                      for n in nodes["items"] if n["metadata"]["name"] in self.nodes]
        if not node_usage:
            raise RuntimeError("Kubernetes Metrics API: no metrics for the selected nodes")
        return {"source": "kubernetes-metrics-api", "containers": containers, "nodes": node_usage}


class Compose:
    def __init__(self, repo):
        self.cli = shlex.split(os.environ.get("RESOURCE_DOCKER", "docker"))
        if not self.cli:
            raise ValueError("RESOURCE_DOCKER is empty")
        self.file = str(Path(os.environ.get("RESOURCE_COMPOSE_FILE", repo / "compose.yaml")).resolve())
        self.declared = command("Compose configuration", self.cli + [
            "compose", "-f", self.file, "config", "--no-interpolate", "--no-env-resolution", "--format", "json"])
        self.project = (os.environ.get("RESOURCE_COMPOSE_PROJECT") or
                        os.environ.get("COMPOSE_PROJECT_NAME") or self.declared.get("name"))
        if not self.project or not re.fullmatch(r"[a-z0-9][a-z0-9_-]*", self.project):
            raise ValueError("set RESOURCE_COMPOSE_PROJECT to the running Compose project")
        self.known = {}

    def ids(self):
        return command("Compose container discovery", self.cli + [
            "ps", "--filter", "label=com.docker.compose.project=" + self.project,
            "--format", "{{.ID}}"], json_output=False).split()

    def inspect(self, ids):
        if not ids:
            raise RuntimeError("Compose: no running containers in the selected project")
        result = command("Docker container configuration", self.cli + ["inspect", *ids])
        selected = []
        fields = ("Memory", "MemoryReservation", "MemorySwap", "NanoCpus", "CpuQuota",
                  "CpuPeriod", "CpuShares", "CpusetCpus", "CpusetMems", "PidsLimit", "OomKillDisable")
        for c in result:
            host, config = c["HostConfig"], c["Config"]
            cores = (host.get("NanoCpus") or 0) / 1e9
            if not cores and (host.get("CpuQuota") or 0) > 0:
                cores = host["CpuQuota"] / (host.get("CpuPeriod") or 100000)
            item = {"id": c["Id"], "name": c["Name"].lstrip("/"),
                    "service": config.get("Labels", {}).get("com.docker.compose.service"),
                    "image": config.get("Image"), "imageId": c.get("Image"),
                    "restartCount": c.get("RestartCount"), "startedAt": c.get("State", {}).get("StartedAt"),
                    "effectiveCpuLimitCores": cores or None,
                    "effectiveMemoryLimitBytes": host.get("Memory") or None,
                    "hostConfig": {k: host.get(k) for k in fields}}
            self.known[c["Id"][:12]] = item
            selected.append(item)
        return selected

    def snapshot(self):
        containers = self.inspect(self.ids())
        info = command("Docker daemon information", self.cli + ["info", "--format", "{{json .}}"])
        keys = ("cpus", "cpu_count", "cpu_period", "cpu_quota", "cpu_shares", "cpuset",
                "mem_limit", "mem_reservation", "memswap_limit", "pids_limit", "deploy")
        declared = {}
        for name, service in self.declared.get("services", {}).items():
            declared[name] = {k: service[k] for k in keys if k in service and k != "deploy"}
            if "deploy" in service:
                declared[name]["deploy"] = {k: service["deploy"][k] for k in ("replicas", "resources")
                                            if k in service["deploy"]}
        return {"project": self.project, "composeFile": self.file,
                "declaredServiceResources": declared, "containers": containers,
                "daemon": {k: info.get(k) for k in ("Name", "ID", "ServerVersion", "NCPU", "MemTotal",
                                                  "KernelVersion", "OperatingSystem", "Architecture")}}

    def sample(self):
        ids = self.ids()
        if not ids:
            raise RuntimeError("Compose: no running containers in the selected project")
        if any(i[:12] not in self.known for i in ids):
            self.inspect(ids)
        output = command("Docker stats", self.cli + [
            "stats", "--no-stream", "--format", "{{json .}}", *ids], json_output=False)
        containers = []
        for line in output.splitlines():
            row = json.loads(line)
            cpu = float(row["CPUPerc"].rstrip("%"))
            used, limit = map(docker_bytes, row["MemUsage"].split("/"))
            key = row["ID"][:12]
            containers.append({"id": key, "container": row["Name"],
                               "service": self.known.get(key, {}).get("service"),
                               "cpuCores": cpu / 100, "cpuPercentOfOneCore": cpu,
                               "memoryBytes": used, "statsMemoryLimitBytes": limit})
        if len(containers) != len(ids):
            raise RuntimeError("Docker stats: missing container metrics")
        return {"source": "docker-stats", "containers": containers, "nodes": []}


def aggregate(samples, load_started_at=None):
    groups, seen = {}, set()
    for sample in samples:
        if sample["phase"] != "load" or sample.get("error"):
            continue
        rows = [("container/" + c["id"], c) for c in sample["target"]["containers"]]
        rows += [("node/" + n["id"], n) for n in sample["target"]["nodes"]]
        rows += [("loadGeneratorHost", {"cpuCores": sample["host"]["cpuCores"],
                                       "memoryBytes": sample["host"]["memoryUsedBytes"]})]
        for key, row in rows:
            source_time = row.get("usageTimestamp")
            if source_time and load_started_at:
                if datetime.fromisoformat(source_time.replace("Z", "+00:00")) <= datetime.fromisoformat(load_started_at):
                    continue
            measurement = key, source_time or sample["sampledAt"]
            if measurement in seen:
                continue
            seen.add(measurement)
            group = groups.setdefault(key, {"cpuCores": [], "memoryBytes": []})
            for metric in group:
                if row.get(metric) is not None:
                    group[metric].append(row[metric])
    return {key: {metric: {"samples": len(values), "mean": sum(values) / len(values), "max": max(values)}
                  for metric, values in metrics.items() if values} for key, metrics in groups.items()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--summary", required=True, type=Path)
    parser.add_argument("--samples", required=True, type=Path)
    parser.add_argument("--k6-summary", required=True, type=Path)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    load_command = args.command[1:] if args.command[:1] == ["--"] else args.command
    report = {"schemaVersion": 1, "target": os.environ.get("RESOURCE_TARGET"),
              "startedAt": now(), "status": "failed", "errors": [],
              "samplesFile": str(args.samples), "k6SummaryFile": str(args.k6_summary),
              "units": {"cpuCores": "logical CPU cores (1.0 = one fully busy core)",
                        "memoryBytes": "bytes; Kubernetes working set / Docker cache-subtracted usage",
                        "host": "load-generator Linux /proc view, including k6 and monitoring"},
              "aggregation": "Arithmetic mean and maximum of samples. Kubernetes source timestamps at/before load start are excluded; repeated source timestamps are counted once."}
    stop, samples, child = threading.Event(), [], None
    exit_code = 2
    old_handlers = {}

    def forward(signum, frame):
        if child and child.poll() is None:
            try:
                os.killpg(child.pid, signum)
            except ProcessLookupError:
                pass

    try:
        interval = float(os.environ.get("RESOURCE_INTERVAL", "5"))
        if not math.isfinite(interval) or interval < 1:
            raise ValueError("RESOURCE_INTERVAL must be a finite number >= 1 second")
        if not load_command:
            raise ValueError("missing k6 command")
        repo = Path(__file__).resolve().parents[3]
        host = Host()
        report["loadGeneratorHost"] = host.settings()
        collector = Kubernetes() if report["target"] == "k8s" else Compose(repo)
        report["intervalSeconds"] = interval
        report["allocationStart"] = collector.snapshot()
        with args.samples.open("w") as stream:
            def sample(phase):
                started = time.monotonic()
                row = {"sampledAt": now(), "phase": phase}
                try:
                    row["target"] = collector.sample()
                    row["host"] = host.sample()
                except Exception as error:
                    row["error"] = str(error)
                    report["errors"].append({"at": row["sampledAt"], "stage": "sample", "message": str(error)})
                row["collectionSeconds"] = time.monotonic() - started
                samples.append(row)
                stream.write(json.dumps(row, ensure_ascii=False) + "\n")
                stream.flush()
                return "error" not in row

            if not sample("baseline"):
                raise RuntimeError("resource preflight failed; k6 was not started")
            for signum in (signal.SIGINT, signal.SIGTERM):
                old_handlers[signum] = signal.signal(signum, forward)
            child = subprocess.Popen(load_command, start_new_session=True)
            report["loadStartedAt"] = now()

            def monitor():
                while not stop.is_set():
                    start = time.monotonic()
                    sample("load")
                    stop.wait(max(0, interval - (time.monotonic() - start)))

            worker = threading.Thread(target=monitor, name="resource-sampler")
            worker.start()
            try:
                exit_code = child.wait()
                if exit_code < 0:
                    exit_code = 128 - exit_code
            finally:
                report["loadFinishedAt"] = now()
                stop.set()
                worker.join()
        try:
            report["allocationEnd"] = collector.snapshot()
        except Exception as error:
            report["errors"].append({"at": now(), "stage": "finalSnapshot", "message": str(error)})
        report["status"] = "partial" if report["errors"] else "complete"
    except KeyboardInterrupt:
        exit_code = 130
        report["errors"].append({"at": now(), "stage": "interrupted", "message": "interrupted before load"})
    except Exception as error:
        report["errors"].append({"at": now(), "stage": "setup", "message": str(error)})
        print(f"[PowerID] 資源測定エラー: {error}", file=sys.stderr)
    finally:
        for signum, handler in old_handlers.items():
            signal.signal(signum, handler)
        report["finishedAt"] = now()
        report["k6ExitCode"] = exit_code if child else None
        report["loadSamples"] = sum(s["phase"] == "load" and not s.get("error") for s in samples)
        report["aggregates"] = aggregate(samples, report.get("loadStartedAt"))
        if child and not any(k.startswith("container/") for k in report["aggregates"]):
            report["status"] = "partial"
            report["errors"].append({"at": now(), "stage": "freshMetrics",
                                     "message": "no fresh container metrics during load; use a longer test"})
        if not report["loadSamples"] and child:
            report["status"] = "partial"
            report["errors"].append({"at": now(), "stage": "samples", "message": "no usable load samples"})
        if args.k6_summary.exists():
            try:
                summary = json.loads(args.k6_summary.read_text())
                summary["resourceRecording"] = {"target": report["target"], "status": report["status"],
                                               "summaryFile": str(args.summary), "samplesFile": str(args.samples)}
                write_json(args.k6_summary, summary)
            except (OSError, ValueError):
                report["status"] = "partial"
                report["errors"].append({"at": now(), "stage": "summaryLink",
                                         "message": "could not link the k6 summary"})
        write_json(args.summary, report)
        print(f"[PowerID] 資源測定: {report['status']} / load samples={report['loadSamples']}")
        for key, metrics in report["aggregates"].items():
            if key.startswith("container/"):
                cpu, mem = metrics.get("cpuCores", {}), metrics.get("memoryBytes", {})
                print(f"  {key[10:]}: CPU mean={cpu.get('mean', 0):.3f} / max={cpu.get('max', 0):.3f} cores"
                      f" | memory mean={mem.get('mean', 0)/2**20:.1f} / max={mem.get('max', 0)/2**20:.1f} MiB")
    return exit_code if exit_code else (0 if report["status"] == "complete" else 2)


if __name__ == "__main__":
    sys.exit(main())

