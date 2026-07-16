# 💀 Mayhem Chaos Engineering Engine

[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://golang.org)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-v1.36+-blue?logo=kubernetes&logoColor=white)](https://kubernetes.io)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)
[![Dashboard](https://img.shields.io/badge/Dashboard-Live_WebSocket-orange)](http://localhost:8082)

> **Break production. Safely.**  
> Mayhem is a Kubernetes-native Chaos Engineering Engine for executing controlled failure experiments.  
> *Not just another operator.*

---

## 👁️ The Vision

Modern distributed systems rarely fail because a single pod crashes—they fail because multiple small issues interact in unexpected ways. Mayhem enables engineers to proactively validate these failure scenarios before they impact users.

### Future Vision: The Scenario Engine
Rather than executing single, point-in-time faults, Mayhem's core objective is to model real-world cascading production outages using **Scenarios**:

$$\text{Scenario} \longrightarrow \text{Experiment 1 (e.g., Redis Latency)} \longrightarrow \text{Experiment 2 (e.g., Kill Payment Pod)} \longrightarrow \text{Experiment 3 (e.g., CPU Stress)} \longrightarrow \text{Observe \& Recover}$$

This enables the creation of complex, orchestrated failure campaigns (e.g., "Checkout Outage Scenario") containing multiple sequential, timed steps.

---

## ⚡ Quick Start (5-Minute Guide)

Get Mayhem up and running in your local Kubernetes cluster in under 5 minutes.

### 1. Install CRDs
Apply the custom resources (`ChaosExperiment`, `ChaosSchedule`, `ChaosPolicy`, `ChaosTemplate`) to your cluster:
```bash
make install
```

### 2. Build the Binaries
Build the embedded React assets and compile the Go binaries for the controller and CLI:
```bash
make build
```

### 3. Run the Controller
Start the manager reconciliation loop locally using your active kubeconfig:
```bash
./bin/controller
```

### 4. Create an Experiment
Inject `150ms` of network latency into an `nginx` deployment in the `default` namespace:
```bash
# Apply a chaos experiment manifest
kubectl apply -f - <<EOF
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
    maxAffectedPods: "1"
EOF
```

### 5. Launch the Dashboard
Open the real-time WebSocket dashboard in your browser:
```bash
./bin/mayhem dashboard --port 8082
```
Access the UI at `http://localhost:8082` to view real-time experiment status, active schedules, and safety policies.

---

## 🔌 Core Capabilities

* **🔌 Extensible Experiment Engine**: Dynamic target resolution matching deployment selectors, with modular chaos fault injectors including pod termination, resource stress, and network latency.
* **🛡️ Safety Policies (`ChaosPolicy`)**: Define cluster-wide safety boundaries to restrict experiments from executing in production namespaces, on critical node pools, or exceeding duration caps.
* **⏰ Automated Scheduling (`ChaosSchedule`)**: Schedule recurring experiments with cron expressions. Supports concurrency parameters: `Allow` concurrent runs, `Forbid` new runs, or `Replace` active runs.
* **⚡ Deterministic Automatic Rollback**: Automatically reverts all injected faults once the experiment duration expires or if safety guardrails are violated.
* **📊 Live Web Dashboard**: A real-time, dark-mode React application powered by WebSocket streams for instant status monitoring, cluster resource mapping, and execution control.
* **🏥 Live Guardrails**: Enforce liveness and health conditions during execution. Supported/planned health check providers:
  * **Kubernetes Conditions** *(Implemented)*
  * **Prometheus Alerts** *(Planned)*
  * **HTTP Health Checks** *(Planned)*

---

## 📖 Documentation & Architecture

For deeper technical details and guides, refer to:

* 🏗️ [Architecture & Internals](docs/architecture.md) — Pipeline details, sequence diagrams, and directory structure.
* 💻 [Contributing Guide](docs/contributing.md) — How to add new chaos actions or extend the Web dashboard.
* ⚖️ [MIT License](LICENSE) — Licensing terms.
