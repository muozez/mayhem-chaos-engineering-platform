# Contributing to Mayhem

We welcome contributions to Mayhem! Below is a guide to help you get started with extending the engine's capabilities.

---

## 🔌 Adding a New Chaos Action

All chaos fault injectors implement the modular `Action` interface in `internal/actions/interface.go`.

### The Action Interface
```go
type Action interface {
    Validate(...) error
    Execute(...) error
    Rollback(...) error
}
```

### Steps to implement a new action (e.g. `PacketCorruption`):
1. **Define Schema**: If your action requires new configuration parameters, update `api/v1alpha1/types.go` and regenerate code:
   ```bash
   controller-gen object paths="./..."
   ```
2. **Implement Methods**: Create a file under `internal/actions/` (e.g., `internal/actions/network/corruption.go`). Write the `Validate`, `Execute`, and `Rollback` logic matching the interface.
3. **Register Action**: Update the factory switch-case in `internal/actions/factory.go` to match the new action name string and return your instance.
4. **Validation Bounds**: Add static/dynamic limit checks for the new configuration fields under `internal/safety/validator.go`.

---

## 💻 Extending the Web UI Dashboard

The user interface is an embedded React SPA located in `internal/dashboard/web`.

### Local Setup
1. Move to the workspace:
   ```bash
   cd internal/dashboard/web
   ```
2. Install npm packages and start the Vite dev server with hot-reloading:
   ```bash
   npm install
   npm run dev
   ```

### Adding a New Tab
1. Open `src/App.jsx`.
2. Add a new tab string element to the tab state switcher (`activeTab`).
3. Render your custom dashboard widgets, listings, or control panels.
4. Register any API endpoints or extend `/api/ws` WebSocket messages in `internal/dashboard/server.go` to stream data to your new tab in real-time.
