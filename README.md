# 💀 Mayhem Chaos Engineering Engine

> **Break production. Safely.**  
> Mayhem is an engine, not just another operator. It is a Kubernetes-native Chaos Engineering Engine for executing controlled failure experiments with built-in safety policies and automatic rollback.

Modern distributed systems rarely fail because a single pod crashes—they fail because multiple small issues interact in unexpected ways. Mayhem enables engineers to proactively validate these failure scenarios before they impact users.

---

## 🚀 Core Philosophy & Features

Mayhem is designed with a strict focus on **controlled experiments**, **safety guardrails**, and **deterministic rollback**. Unlike platforms that indiscriminately disrupt infrastructure, Mayhem enforces precise limits on blast radius, concurrency, and target selection.

### Feature Hierarchy
1. **🔌 Extensible Experiment Engine**: Dynamic target matching and modular chaos fault injectors including pod termination, resource stress, and network impairments.
2. **🛡️ Safety Policies (`ChaosPolicy`)**: Define cluster-wide safety rules. Prevent chaos executions in critical namespaces, restrict node groups, or limit execution duration.
3. **⏰ Automated Scheduling (`ChaosSchedule`)**: Schedule recurring experiments using cron syntax. Supports concurrency settings: `Allow` concurrent runs, `Forbid` new runs, or `Replace` active runs.
4. **⚡ Deterministic Automatic Rollback**: Automatically reverts all injected faults once the experiment duration expires or if safety guardrails are violated.
5. **📊 Live Web Dashboard**: A real-time, dark-mode React application powered by WebSocket streams for instant status monitoring, cluster resource mapping, and execution control.

---

## 🏗️ Architecture & Pipeline

Mayhem separates concern into clear architectural layers. At the heart of Mayhem is the experiment execution pipeline—the "brain" of the engine:

$$\text{Experiment} \longrightarrow \text{Validation} \longrightarrow \text{Target Resolution} \longrightarrow \text{Action Execution} \longrightarrow \text{Guardrails} \longrightarrow \text{Rollback} \longrightarrow \text{Status Update}$$

### 🔌 The Extensible Action Interface
Adding new failure scenarios to Mayhem is highly straightforward. Every fault injector implements the clean Go interface found in `internal/actions/interface.go`:

```go
// Action defines the interface for verifying, injecting, and rolling back chaos faults.
type Action interface {
	// Validate verifies action-specific requirements or constraints before execution.
	Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error
	// Execute performs the chaos fault injection on targeted resources.
	Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error
	// Rollback removes/reverts the chaos injection.
	Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error
}
```

---

## 🛡️ Guardrails

Guardrails continuously evaluate user-defined health conditions during experiment execution to prevent cascading failures.

* **Supported/Planned Providers**:
  * **Kubernetes Conditions** *(Implemented)*: Inspects target pod liveness, readiness, and restart counts.
  * **Prometheus Alerts** *(Planned)*: Queries live Prometheus metric thresholds (e.g. error rate percentage).
  * **HTTP Health Checks** *(Planned)*: Hits configured microservice health endpoints periodically.

---

## 📂 Repository File Tree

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
│   │   └── web/               # React Web UI Dashboard Source (React, Vite, Tailwind CSS v4)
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
2. **Implement Injector**: Create a file under `internal/actions/` (e.g. `internal/actions/network/corruption.go`). Implement the `Action` interface.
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
  - **Scenario Engine**: Move beyond single faults towards multi-step, orchestrated failure campaigns.

### The Vision: Scenario Engine
In future releases, we will introducing the **Scenario** concept to capture true production failures:

$$\text{Scenario} \longrightarrow \text{Experiment 1 (e.g. Redis Latency)} \longrightarrow \text{Experiment 2 (e.g. Kill Payment Pod)} \longrightarrow \text{Experiment 3 (e.g. CPU Stress)} \longrightarrow \text{Observe / Recovery}$$

Instead of injecting a single point of failure, scenarios represent complex cascades of issues (e.g., "Checkout Failure Scenario") that occur dynamically.

---

## ⚖️ License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for the full license text.
