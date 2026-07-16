# Contributing to Mayhem 💀

We welcome contributions to Mayhem! Whether you are reporting bugs, fixing typos, adding new chaos fault injectors, or improving the dashboard, your help is highly appreciated.

---

## 🛠️ Local Development Setup

To set up a local development sandbox for Mayhem, follow these steps:

### Prerequisites
* Go `1.26` or higher
* Node.js & npm (for Web Dashboard)
* Kubernetes cluster (e.g., Minikube, Kind)

### Build automation commands:
* **Compile and build everything**:
  ```bash
  make build
  ```
* **Run Go test suites**:
  ```bash
  make test
  ```
* **Install/uninstall custom resource manifests**:
  ```bash
  make install
  make uninstall
  ```

---

## 🔌 Adding a New Chaos Action

All chaos fault injectors implement the modular `Action` interface in `internal/actions/interface.go`.

### The Action Interface
```go
type Action interface {
    // Validate verifies parameters and constraints before enjecting faults.
    Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error
    // Execute performs the chaos fault injection on targeted resources.
    Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error
    // Rollback removes/reverts the chaos injection.
    Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error
}
```

### Steps to implement a new action (e.g. `PacketCorruption`):
1. **Define Schema**: If your action requires new configuration parameters, update `api/v1alpha1/types.go` and regenerate code:
   ```bash
   controller-gen object paths="./..."
   ```
2. **Implement Injector**: Create a file under `internal/actions/` (e.g., `internal/actions/network/corruption.go`). Implement the `Action` interface.
3. **Register Action**: Update the factory switch-case in `internal/actions/factory.go` to match the new action name string and return your instance.
4. **Validation Bounds**: Add static/dynamic limit checks for the new configuration fields under `internal/safety/validator.go`.

---

## 💻 Extending the Web UI Dashboard

The user interface is an embedded React SPA located in `internal/dashboard/web`.

### Running Web Server with Hot Reloading
1. Move to the web workspace:
   ```bash
   cd internal/dashboard/web
   ```
2. Install npm packages and start the Vite dev server with hot-reloading:
   ```bash
   npm install
   npm run dev
   ```
3. The React app is configured to proxy API and WebSocket connections to the backend running on port `8082`.

### Adding a New Tab
1. Open `src/App.jsx`.
2. Add a new tab string element to the tab state switcher (`activeTab`).
3. Render your custom dashboard widgets, listings, or control panels.
4. Register any API endpoints or extend `/api/ws` WebSocket messages in `internal/dashboard/server.go` to stream data to your new tab in real-time.
