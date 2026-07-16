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

### 📂 Detailed File Structure Tree

```text
mayhem/
├── api/
│   └── v1alpha1/              # Kubernetes API Custom Resource Definition Schemas
│       ├── types.go           # Core Go structs representing spec/status of experiments, schedules, policies
│       └── zz_generated...   # DeepCopy auto-generated helper functions
├── cmd/
│   ├── controller/            # Spawns the main reconciler daemon
│   │   └── main.go            # Registers custom reconcilers and runs manager
│   └── mayhem/                # Unified CLI entrypoint
│       ├── commands.go        # Defines Cobra commands (apply, pause, resume, dashboard)
│       └── main.go            # Route configurations for CLI execution
├── config/
│   └── crd/                   # YAML manifests generated from types.go for cluster installation
├── examples/                  # Standard YAML templates for experiments, schedules, and policies
├── internal/
│   ├── actions/               # Injectors performing faults (common, network, node, podkill, stress)
│   │   ├── common/            # Shared utilities for execution
│   │   ├── network/           # TC (traffic control) filters for latency & packet loss
│   │   ├── node/              # Node level cordon and drain routines
│   │   ├── podkill/           # Pod random deletion execution logic
│   │   └── stress/            # CPU/Memory resource stressors
│   ├── controller/            # Reconcilers running state machines
│   │   ├── controller.go      # Validating -> Running -> Rollback loop of ChaosExperiment
│   │   └── schedule_controller.go # Runs cron triggering schedules
│   ├── dashboard/             # WebSocket API server hosting dashboard
│   │   ├── server.go          # HTTP API handlers, gorilla/websocket state streams
│   │   └── web/               # React Vite dashboard frontend workspace
│   │       ├── src/           # SPA components (App.jsx, main.jsx, index.css)
│   │       └── index.html     # HTML base frame importing Outfit Google Fonts
│   ├── events/                # Records warning and informational event logs to k8s API
│   ├── guardrails/            # Checks live metrics/logs to verify if target is healthy
│   ├── metrics/               # Exposes custom Prometheus instrumentation metrics
│   ├── resolver/              # Dynamically resolves GroupVersionResource for generic objects
│   ├── rollback/              # Invokes reversal of faults upon expiration or violation
│   ├── safety/                # Static and dynamic validation policies
│   └── scheduler/             # Parsers for schedules cron strings
├── Makefile                   # Automation for install, build, test, and uninstall actions
├── go.mod                     # Project dependencies
└── LICENSE                    # MIT License file
```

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

## 💻 Developer & Contribution Guide

We welcome contributions to Mayhem! Below is the step-by-step guide to adding new features.

### How to Add a New Chaos Action
To implement a new chaos injection type (e.g., `PacketCorruption`):
1. **Define Schema**: Update the types in `api/v1alpha1/types.go` if you need new configuration fields. Regenerate code if changes are made:
   ```bash
   # If controller-gen is installed:
   controller-gen object paths="./..."
   ```
2. **Implement Injector**: Create a folder/file under `internal/actions/` (e.g. `internal/actions/network/corruption.go`). Implement the `Action` interface:
   ```go
   type Action interface {
       Inject(ctx context.Context, target Target, config Config) error
       Recover(ctx context.Context, target Target, config Config) error
   }
   ```
3. **Register Action**: Update `internal/actions/factory.go` to match the new action string type and instantiate your implementation.
4. **Validation Rules**: Update validation methods in `internal/safety/validator.go` to inspect the bounds of your new action.

### How to Add a New Dashboard Tab
1. Navigate to the web workspace:
   ```bash
   cd internal/dashboard/web
   ```
2. Open `src/App.jsx`.
3. Add a new tab string in `activeTab` states.
4. Render your custom dashboard view or graphs inside the tab content switcher.
5. In the backend `internal/dashboard/server.go`, register any new REST endpoint or add WebSocket stream data to `sendWSUpdate()` so it streams dynamically to the frontend.

---

## 📅 Future Updates & Roadmap

We are planning the following enhancements for the upcoming releases:

- 🚀 **v0.3 Roadmap**:
  - **Dynamic Metrics Integrations**: Directly fetch Prometheus/Grafana alert states during experiment execution to trigger automatic rollbacks on SLO breaches.
  - **Multi-Cluster Chaos**: Control and inject failures across multiple remote Kubernetes clusters from a single management console.
  - **Event Webhook Triggers**: Support external notifications (Slack, Discord, PagerDuty) on chaos injection starts, failures, and rollbacks.
  - **UI Configuration Builder**: An interactive visual YAML form builder inside the React dashboard to configure advanced experiment schemas without raw typing.

---

## ⚖️ License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for the full license text.
