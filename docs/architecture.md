# Mayhem Architecture & Internals Reference

This document provides a detailed breakdown of the technical design, core patterns, state machines, and sequence flow of the **Mayhem Chaos Engineering Engine**.

---

## 1. Architectural Tenets

Mayhem is built on three core design principles:

* **Declarative Isolation**: Chaos is declared using Kubernetes CRDs, integrating directly with existing GitOps pipelines.
* **Blast-Radius Boundaries**: Strict pre-execution validation checks ensure that experiments cannot exceed global duration caps, affect core infrastructure namespaces, or impact forbidden node pools.
* **Fail-Safe Automatic Recovery**: All failure injections are time-bound. If the manager crashes, connection fails, or a target's health checks violate guardrail policies, Mayhem triggers an immediate rollback to clean up the cluster.

---

## 2. Component Design & System Layout

```text
                                  ┌────────────────────────┐
                                  │   Platform Operator    │
                                  └───────────┬────────────┘
                                              │ (kubectl / Web UI)
                                              ▼
                                  ┌────────────────────────┐
                                  │  Kubernetes API Server │
                                  └─────┬────────────▲─────┘
                   Watches / Updates    │            │ Pushes Cluster State
                  (ChaosExperiment CR)  │            │
                                        ▼            │
  ┌──────────────────────────────────────────────────┴────────────────────────────────┐
  │                           Mayhem Controller Daemon                                │
  │                                                                                   │
  │  ┌───────────────────────┐   ┌───────────────────────┐   ┌─────────────────────┐  │
  │  │ Experiment Controller │   │  Schedule Controller  │   │  Safety Validator   │  │
  │  │  - Reconciles State   │   │  - Parses Cron Strings│   │  - Namespace Checks │  │
  │  │  - Triggers Rollbacks │   │  - Enforces Policies  │   │  - Max Pod Limits   │  │
  │  └──────────┬────────────┘   └───────────┬───────────┘   └──────────┬──────────┘  │
  │             │                            │                          │             │
  │             │                            ▼                          │             │
  │             │                     Spawns Experiments                │             │
  │             ▼                                                       ▼             │
  │  ┌───────────────────────┐                               ┌─────────────────────┐  │
  │  │   Execution Factory   │◄──────────────────────────────┤  Guardrails Check   │  │
  │  │  - Dispatches Action  │                               │  - Pod Health Loop  │  │
  │  └──────────┬────────────┘                               └─────────────────────┘  │
  │             │                                                                     │
  └─────────────┼─────────────────────────────────────────────────────────────────────┘
                │
                ▼ (Fault Injection / Recovery)
  ┌───────────────────────────────────────────────────────────────────────────────────┐
  │                              Kubernetes Data Plane                                │
  │                                                                                   │
  │    ┌──────────────────┐        ┌──────────────────┐        ┌──────────────────┐   │
  │    │   Target Pod A   │        │   Target Pod B   │        │   Target Node C  │   │
  │    └──────────────────┘        └──────────────────┘        └──────────────────┘   │
  └───────────────────────────────────────────────────────────────────────────────────┘
```

### Key Packages & Roles

* **`mayhem/api/v1alpha1`**: Houses the Custom Resource Definitions (CRDs). The schemas are structured in Go with struct tags mapping directly to OpenAPI properties used by `sigs.k8s.io/controller-runtime`.
* **`mayhem/internal/controller`**: Implements the reconciliation loops. 
  * `ExperimentReconciler`: Watches `ChaosExperiment` resources, driving them through their state machine phases (`Validating`, `Running`, `RollingBack`, `Completed`, `Failed`).
  * `ScheduleReconciler`: Evaluates cron expressions and determines when to trigger new instances, honoring concurrency options (`Allow`, `Forbid`, `Replace`).
* **`mayhem/internal/actions`**: Fault injection implementation modules. Dispatches execution based on the action spec type (e.g., `PodKill`, `NetworkLatency`, `CPUStress`).
* **`mayhem/internal/safety`**: Validates blast-radius limits before actions are sent to execution. It fetches active cluster-wide `ChaosPolicies` and checks forbidden node labels and protected namespaces.
* **`mayhem/internal/guardrails`**: Evaluates targets' real-time health during the `Running` phase. It continuously verifies pod liveness, readiness, and restarts.
* **`mayhem/internal/dashboard`**: A lightweight HTTP and WebSocket server that streams updates to the React client, providing low-latency visibility into the active cluster chaos.

---

## 3. Experiment Lifecycle State Machine

A `ChaosExperiment` transitions through a strict set of phases to guarantee cluster safety:

```text
[Pending]
   │
   ▼
[Validating] ─────────► (Validation Fails) ─────────► [Failed]
   │
   ▼ (Passes Safety Policies)
[Running] ────────────► (Guardrail Violation) ──────► [RollingBack]
   │                                                       │
   ▼ (Duration Expires)                                    ▼
[RollingBack] ────────► (Rollback Done) ────────────► [Completed] / [Failed]
```

* **Pending**: The experiment is registered by the Kubernetes API.
* **Validating**: The reconciler queries cluster-wide `ChaosPolicies` to verify target parameters and namespace constraints.
* **Running**: The fault engine injects the disruption (e.g., configuring TC network loss, stress utilities). The reconciler spawns a background ticker loop evaluating guardrails.
* **RollingBack**: Reverts the chaos configuration (e.g., deleting network filter rules, recovering cordoned nodes) to guarantee cluster return to baseline health.
* **Completed**: The rollback was successful and the experiment completed its planned duration.
* **Failed**: Either validation failed, a safety policy was violated during execution, or rollback encountered errors.

---

## 4. Sequence Flow Diagram

```mermaid
sequenceDiagram
    autonumber
    actor Operator as Platform Operator
    participant UI as React Web UI / CLI
    participant K8s as Kubernetes API
    participant Mgr as Mayhem Controller
    participant Safety as Safety Validator
    participant Engine as Experiment Engine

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

## 5. WebSocket State Stream (JSON Schema)

The dashboard server streams cluster-wide snapshots every second over `/api/ws`. The payload represents the current state of the engine:

```json
{
  "stats": {
    "activeExperimentsCount": 1,
    "completedExperimentsCount": 14,
    "totalExperimentsCount": 15,
    "activeSchedulesCount": 2,
    "activePoliciesCount": 1
  },
  "experiments": [
    {
      "metadata": {
        "name": "nginx-latency-test",
        "namespace": "default",
        "uid": "ff83c00a-2c7d-4d81-92f8-6963bd6c1e3b"
      },
      "spec": {
        "target": { "kind": "Deployment", "name": "nginx", "namespace": "default" },
        "action": { "type": "NetworkLatency", "duration": "30s" }
      },
      "status": {
        "phase": "Running",
        "startTime": "2026-07-16T11:00:00Z",
        "message": "Chaos fault injected successfully"
      }
    }
  ],
  "schedules": [],
  "policies": [],
  "events": [
    {
      "type": "Normal",
      "reason": "ExperimentInjected",
      "message": "Latency fault of 150ms injected into deployment nginx",
      "timestamp": "2026-07-16T11:00:01Z"
    }
  ]
}
```
