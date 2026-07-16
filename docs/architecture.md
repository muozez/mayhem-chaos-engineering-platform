# Mayhem Architecture & Internals

This document details the architectural layout, core execution pipeline, and sequence diagrams of the **Mayhem Chaos Engineering Engine**.

---

## 🧠 Core Execution Pipeline

Mayhem uses a strict step-by-step state machine for executing chaos experiments. Every run moves through the following pipeline sequentially:

```text
Experiment
    │
    ▼
Validation
    │
    ▼
Target Resolution
    │
    ▼
Action Execution
    │
    ▼
Guardrails (Loop)
    │
    ▼
Rollback
    │
    ▼
Status Update
```

1. **Validation**: Static safety validation checking forbidden namespaces, policies, and parameters.
2. **Target Resolution**: Locates the specific pods, deployments, or nodes matching the selection query.
3. **Action Execution**: Calls the target fault injector (e.g. TC network filter, stress daemon).
4. **Guardrails**: Runs a background evaluation loop checking liveness and health conditions.
5. **Rollback**: Cleans up all injected faults, restoring resources to their original state.
6. **Status Update**: Saves outcomes, events, and performance logs to the Kubernetes API.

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

## 📂 Repository File Tree

```text
mayhem/
├── api/
│   └── v1alpha1/              # Kubernetes API CRD Schemas (types.go)
├── cmd/
│   ├── controller/            # Spawns the main reconciler manager
│   └── mayhem/                # Unified CLI entrypoint and dashboard host
├── config/
│   └── crd/                   # YAML manifests generated for cluster installation
├── examples/                  # Standard YAML templates for experiments, schedules, and policies
├── internal/
│   ├── actions/               # Injectors performing faults (network, node, podkill, stress)
│   ├── controller/            # Kubernetes reconciler controllers
│   ├── dashboard/             # WebSocket API server hosting dashboard
│   │   └── web/               # React Web UI Dashboard Source
│   ├── events/                # Emits events to Kubernetes events logger
│   ├── guardrails/            # Monitors liveness checks during execution
│   ├── metrics/               # Custom Prometheus metrics
│   ├── resolver/              # Dynamically resolves Kubernetes kinds to GVR
│   ├── rollback/              # Invokes rollback actions on fault completion
│   ├── safety/                # Policy and safety limit validator
│   └── scheduler/             # Cron trigger expression parser
├── Makefile                   # Automation scripts
├── go.mod                     # Project dependencies
└── LICENSE                    # MIT License file
```
