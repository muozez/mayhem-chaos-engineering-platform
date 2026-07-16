# 💀 Mayhem Chaos Engineering Platform

> **Break production. Safely.**  
> A Kubernetes-native Chaos Engineering engine designed to inject controlled failures, evaluate real-time safety guardrails, and execute automatic rollbacks.

---

## 🚀 Introduction & Core Purpose

**Mayhem** is a Kubernetes-native Chaos Engineering platform that helps engineering teams validate the resilience of their infrastructure by safely injecting controlled failures into running workloads. Instead of waiting for unpredictable production incidents, Mayhem allows teams to simulate failures under controlled conditions and verify that monitoring, alerting, autoscaling, redundancy, failover, and recovery mechanisms behave as expected.

The platform focuses on **controlled experiments**, **safe execution**, and **automatic recovery**, rather than indiscriminately disrupting infrastructure.

### Why Mayhem?
* **Safety First**: Features static and dynamic `ChaosPolicy` checks, ensuring that experiments never exceed your cluster's safety boundaries or impact forbidden namespaces.
* **Declarative Configuration**: Define experiments, schedules, and policies using standard Kubernetes CRDs.
* **Low Latency Monitoring**: View live experiments, logs, and stats in real-time through a premium WebSocket-powered React dashboard.

---

## ✨ Key Features & Capabilities

* 🛡️ **Blast-Radius Guardrails (`ChaosPolicy`)**: Keep chaos contained. Restrict experiments from running in production namespaces, on critical node pools, or exceeding maximum concurrent duration and pod limits.
* ⏰ **Automated Scheduling (`ChaosSchedule`)**: Schedule periodic chaos runs using cron expressions. Supported concurrency policies include `Allow`, `Forbid`, and `Replace`.
* 💻 **Premium WebSocket Dashboard**: React SPA built with Tailwind CSS v4 and Google Font Outfit. Embedded directly into the Go binary (`//go:embed`) for a zero-dependency deployment.
* ⚡ **Fault Injections**:
  * **Pod Disruption**: `PodKill` deletes matching pods randomly.
  * **Resource Stress**: `CPUStress` and `MemoryStress` consume target CPU cycles and RAM.
  * **Network Anomalies**: `NetworkLatency`, `PacketLoss`, and `DNSFailure` test application timeouts and network partition handling.
  * **Node Operations**: `NodeCordon` and `NodeDrain` simulate physical machine failure.

---

## 🏗️ Architecture & Component Design

Mayhem is designed with modular packages to isolate concerns. The manager reconciles three main Custom Resource Definitions (CRDs).

### 📂 Repository Folder Structure
* 📁 `api/v1alpha1/`: Schema definitions and generated deepcopy methods for CRDs.
* 📁 `cmd/`: Core entrance points:
  * 📁 `controller/`: Spawns the Kubernetes Controller Manager.
  * 📁 `mayhem/`: The unified command-line tool (CLI) supporting resources, templates, schedules, and dashboard hosting.
* 📁 `config/crd/`: Auto-generated YAML manifests for CRDs.
* 📁 `internal/`: Core codebase:
  * 📁 `actions/`: Modular fault enjection actions (common, network, node, podkill, stress).
  * 📁 `controller/`: Kubernetes controller reconciliation loops.
  * 📁 `dashboard/`: WebSocket API server and the React frontend.
    * 📁 `web/`: Vite, React, Tailwind CSS v4, and Outfit font SPA workspace.
  * 📁 `events/`: Event-emitter helper to broadcast Kubernetes event warnings and logs.
  * 📁 `guardrails/`: Core evaluation logic to query live cluster state during execution.
  * 📁 `metrics/`: Custom Prometheus metrics (active experiments, rollbacks, etc.).
  * 📁 `resolver/`: Dynamic GVR resolver to match resource kinds dynamically.
  * 📁 `rollback/`: Rollback and clean-up orchestrator.
  * 📁 `safety/`: Static and dynamic validation handlers.
  * 📁 `scheduler/`: Cron scheduler string parser and triggering logic.

---

## 🔀 Sequence Diagram

The following sequence diagram illustrates the lifecycle of a chaos experiment from injection to automatic validation and rollback:

```mermaid
sequenceDiagram
    autonumber
    actor Operator as Platform Operator
    participant UI as React Web UI / CLI
    participant K8s as Kubernetes API
    participant Mgr as Mayhem Controller
    participant Safety as Safety Validator
    participant Engine as Fault Engine

    Operator->>UI: Submit Chaos Experiment
    UI->>K8s: Create ChaosExperiment CR
    K8s-->>Mgr: Reconcile Trigger
    Mgr->>Mgr: Set Phase: Validating
    Mgr->>Safety: ValidateExperiment(spec, activePolicies)
    
    alt Safety Validation Fails
        Safety-->>Mgr: Policy Violation Error
        Mgr->>K8s: Set Phase: Failed + Record Event
        Mgr-->>UI: Show Failure/Violation Alert
    else Safety Validation Passes
        Safety-->>Mgr: Validation Success
        Mgr->>Mgr: Set Phase: Running
        Mgr->>Engine: InjectFault(target, actionSpec)
        Engine->>K8s: Terminate Pod / Add Network Stress
        
        loop Guardrail Check (Every 5s)
            Mgr->>Safety: EvaluateGuardrails()
            alt Safety Threshold Violated (e.g. Liveness Check Fails)
                Mgr->>Mgr: Set Phase: Rollback
                Mgr->>Engine: RollbackFault()
                Engine->>K8s: Restore Network / Stop Stress
                Mgr->>K8s: Set Phase: Failed
            end
        end

        Note over Mgr: Duration Exceeded
        Mgr->>Mgr: Set Phase: Rollback
        Mgr->>Engine: RollbackFault()
        Engine->>K8s: Cleanup Resources
        Mgr->>K8s: Set Phase: Completed
        Mgr->>K8s: Record Success Event
    end
    Mgr-->>UI: Real-Time WebSocket Push (Live Status)
```

---

## ⚙️ Custom Resource Definitions (CRDs)

Here are the declarative YAML configurations supported by Mayhem:

### 1. ChaosExperiment
```yaml
apiVersion: mayhem.sh/v1alpha1
kind: ChaosExperiment
metadata:
  name: nginx-latency-test
  namespace: default
spec:
  target:
    kind: Deployment
    name: nginx
    namespace: default
  action:
    type: NetworkLatency
    duration: 30s
    config:
      latency: 150ms
  safety:
    maxAffectedPods: "20%" # Limit blast radius to 20% of pods (or integer count, e.g. "2")
```

### 2. ChaosSchedule
```yaml
apiVersion: mayhem.sh/v1alpha1
kind: ChaosSchedule
metadata:
  name: nightly-chaos
  namespace: default
spec:
  schedule: "0 0 * * *" # Cron expression
  concurrencyPolicy: Replace # Allow, Forbid, Replace
  suspend: false # Pause or resume execution
  experimentSpec:
    target:
      kind: StatefulSet
      name: redis
      namespace: default
    action:
      type: PodKill
      duration: 10s
    safety:
      maxAffectedPods: "1"
```

### 3. ChaosPolicy
```yaml
apiVersion: mayhem.sh/v1alpha1
kind: ChaosPolicy
metadata:
  name: global-safety-limits
  namespace: default
spec:
  safety:
    maxDuration: 1h
    maxAffectedPods: "20%"
    forbiddenNamespaces:
      - kube-system
      - kube-public
      - kube-node-lease
    forbiddenNodePools:
      - system-pool
```

---

## 🛠️ Installation & Setup

### Prerequisites
* Go `1.26` or higher
* Node.js & npm (for Web Dashboard)
* Kubernetes cluster (e.g., Minikube, Kind)

### 1. Install Custom Resource Definitions
Apply the CRD manifests to your cluster:
```bash
make install
```

### 2. Compile and Build
Build the embedded React assets and compile Go binaries for `mayhem` CLI and the `controller`:
```bash
make build
```

### 3. Run the Controller
Start the manager reconciliation loop locally using your kubeconfig:
```bash
./bin/controller
```

### 4. Start the Dashboard
Launch the dashboard to manage experiments visually:
```bash
./bin/mayhem dashboard --port 8082
```
Now, navigate to `http://localhost:8082` in your browser.

---

## 💻 Developer Guide

### Frontend Development Workflow
To run the Web Dashboard with hot-reloading during frontend changes:
1. Navigate to the web workspace:
   ```bash
   cd internal/dashboard/web
   ```
2. Install packages and start the Vite dev server:
   ```bash
   npm install
   npm run dev
   ```
3. The React app is configured to proxy API and WebSocket connections to the backend running on port `8082`.

### Backend Development Workflow
* To implement a new chaos injection type, add your action in `internal/actions/` and register it in `factory.go`.
* Run test suites:
  ```bash
  make test
  ```

---

## 📟 CLI Command Reference

The `mayhem` command line utility provides helpers to manage experiments and schedules:

* **List active experiments**:
  ```bash
  ./bin/mayhem experiment list
  ```
* **Describe a resource**:
  ```bash
  ./bin/mayhem experiment describe <name>
  ```
* **Apply resource manifest**:
  ```bash
  ./bin/mayhem apply -f examples/experiment.yaml
  ```
* **Pause / Resume a Schedule**:
  ```bash
  ./bin/mayhem schedule pause <name>
  ./bin/mayhem schedule resume <name>
  ```
* **Manually trigger rollback**:
  ```bash
  ./bin/mayhem experiment stop <namespace> <name>
  ```

---

## ⚖️ MIT License

```text
MIT License

Copyright (c) 2026 Mayhem Chaos Engineering Authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
