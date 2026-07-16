package dashboard

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

//go:embed all:web/dist
var distFS embed.FS

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

var (
	expGVR      = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaosexperiments"}
	templateGVR = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaostemplates"}
	schedGVR    = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaosschedules"}
	policyGVR   = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaospolicies"}
)

type Server struct {
	dynamicClient dynamic.Interface
	kubeClient    kubernetes.Interface
	port          int
}

func NewServer(config *rest.Config, port int) (*Server, error) {
	dyn, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	kube, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	return &Server{
		dynamicClient: dyn,
		kubeClient:    kube,
		port:          port,
	}, nil
}

func (s *Server) Start() error {
	mux := http.NewServeMux()

	// Enable CORS middleware
	corsHandler := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
			next(w, r)
		}
	}

	// WebSocket route
	mux.HandleFunc("GET /api/ws", s.handleWS)

	// API routes (using Go 1.22+ path matching)
	mux.HandleFunc("GET /api/experiments", corsHandler(s.handleListExperiments))
	mux.HandleFunc("POST /api/experiments", corsHandler(s.handleCreateExperiment))
	mux.HandleFunc("DELETE /api/experiments/{namespace}/{name}", corsHandler(s.handleDeleteExperiment))
	mux.HandleFunc("POST /api/experiments/{namespace}/{name}/stop", corsHandler(s.handleStopExperiment))

	mux.HandleFunc("GET /api/templates", corsHandler(s.handleListTemplates))
	mux.HandleFunc("POST /api/templates", corsHandler(s.handleCreateTemplate))
	mux.HandleFunc("DELETE /api/templates/{namespace}/{name}", corsHandler(s.handleDeleteTemplate))

	mux.HandleFunc("GET /api/schedules", corsHandler(s.handleListSchedules))
	mux.HandleFunc("POST /api/schedules", corsHandler(s.handleCreateSchedule))
	mux.HandleFunc("POST /api/schedules/{namespace}/{name}/pause", corsHandler(s.handlePauseSchedule))
	mux.HandleFunc("POST /api/schedules/{namespace}/{name}/resume", corsHandler(s.handleResumeSchedule))
	mux.HandleFunc("DELETE /api/schedules/{namespace}/{name}", corsHandler(s.handleDeleteSchedule))

	mux.HandleFunc("GET /api/policies", corsHandler(s.handleListPolicies))
	mux.HandleFunc("POST /api/policies", corsHandler(s.handleCreatePolicy))
	mux.HandleFunc("DELETE /api/policies/{namespace}/{name}", corsHandler(s.handleDeletePolicy))

	mux.HandleFunc("GET /api/cluster/namespaces", corsHandler(s.handleListNamespaces))
	mux.HandleFunc("GET /api/cluster/workloads", corsHandler(s.handleListWorkloads))
	mux.HandleFunc("GET /api/events", corsHandler(s.handleListEvents))
	mux.HandleFunc("GET /api/metrics", corsHandler(s.handleGetMetrics))

	// Serving the static dashboard SPA files
	mux.HandleFunc("/", s.handleStaticFiles)

	log.Printf("Starting Mayhem Dashboard Server on port %d...", s.port)
	return http.ListenAndServe(fmt.Sprintf(":%d", s.port), mux)
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (s *Server) writeError(w http.ResponseWriter, status int, message string) {
	s.writeJSON(w, status, map[string]string{"error": message})
}

// Handler functions

func (s *Server) handleListExperiments(w http.ResponseWriter, r *http.Request) {
	ns := r.URL.Query().Get("namespace")
	var list *unstructured.UnstructuredList
	var err error

	if ns == "" {
		list, err = s.dynamicClient.Resource(expGVR).List(r.Context(), metav1.ListOptions{})
	} else {
		list, err = s.dynamicClient.Resource(expGVR).Namespace(ns).List(r.Context(), metav1.ListOptions{})
	}

	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		s.writeJSON(w, http.StatusOK, []interface{}{})
		return
	}
	s.writeJSON(w, http.StatusOK, list.Items)
}

func (s *Server) handleCreateExperiment(w http.ResponseWriter, r *http.Request) {
	var obj unstructured.Unstructured
	if err := json.NewDecoder(r.Body).Decode(&obj.Object); err != nil {
		s.writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	ns := obj.GetNamespace()
	if ns == "" {
		ns = "default"
		obj.SetNamespace(ns)
	}

	obj.SetAPIVersion("mayhem.sh/v1alpha1")
	obj.SetKind("ChaosExperiment")

	created, err := s.dynamicClient.Resource(expGVR).Namespace(ns).Create(r.Context(), &obj, metav1.CreateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteExperiment(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	err := s.dynamicClient.Resource(expGVR).Namespace(ns).Delete(r.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.writeError(w, http.StatusNotFound, "Experiment not found")
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]string{"message": "Experiment deleted successfully"})
}

func (s *Server) handleStopExperiment(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	resClient := s.dynamicClient.Resource(expGVR).Namespace(ns)
	obj, err := resClient.Get(r.Context(), name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			s.writeError(w, http.StatusNotFound, "Experiment not found")
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_ = unstructured.SetNestedField(obj.Object, "Rollback", "status", "phase")
	_ = unstructured.SetNestedField(obj.Object, "Stopped via dashboard", "status", "message")

	updated, err := resClient.UpdateStatus(r.Context(), obj, metav1.UpdateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	ns := r.URL.Query().Get("namespace")
	var list *unstructured.UnstructuredList
	var err error

	if ns == "" {
		list, err = s.dynamicClient.Resource(templateGVR).List(r.Context(), metav1.ListOptions{})
	} else {
		list, err = s.dynamicClient.Resource(templateGVR).Namespace(ns).List(r.Context(), metav1.ListOptions{})
	}

	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		s.writeJSON(w, http.StatusOK, []interface{}{})
		return
	}
	s.writeJSON(w, http.StatusOK, list.Items)
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var obj unstructured.Unstructured
	if err := json.NewDecoder(r.Body).Decode(&obj.Object); err != nil {
		s.writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	ns := obj.GetNamespace()
	if ns == "" {
		ns = "default"
		obj.SetNamespace(ns)
	}

	obj.SetAPIVersion("mayhem.sh/v1alpha1")
	obj.SetKind("ChaosTemplate")

	created, err := s.dynamicClient.Resource(templateGVR).Namespace(ns).Create(r.Context(), &obj, metav1.CreateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	err := s.dynamicClient.Resource(templateGVR).Namespace(ns).Delete(r.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"message": "Template deleted"})
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	ns := r.URL.Query().Get("namespace")
	var list *unstructured.UnstructuredList
	var err error

	if ns == "" {
		list, err = s.dynamicClient.Resource(schedGVR).List(r.Context(), metav1.ListOptions{})
	} else {
		list, err = s.dynamicClient.Resource(schedGVR).Namespace(ns).List(r.Context(), metav1.ListOptions{})
	}

	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		s.writeJSON(w, http.StatusOK, []interface{}{})
		return
	}
	s.writeJSON(w, http.StatusOK, list.Items)
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var obj unstructured.Unstructured
	if err := json.NewDecoder(r.Body).Decode(&obj.Object); err != nil {
		s.writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	ns := obj.GetNamespace()
	if ns == "" {
		ns = "default"
		obj.SetNamespace(ns)
	}

	obj.SetAPIVersion("mayhem.sh/v1alpha1")
	obj.SetKind("ChaosSchedule")

	created, err := s.dynamicClient.Resource(schedGVR).Namespace(ns).Create(r.Context(), &obj, metav1.CreateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePauseSchedule(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	resClient := s.dynamicClient.Resource(schedGVR).Namespace(ns)
	obj, err := resClient.Get(r.Context(), name, metav1.GetOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_ = unstructured.SetNestedField(obj.Object, true, "spec", "suspend")
	updated, err := resClient.Update(r.Context(), obj, metav1.UpdateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleResumeSchedule(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	resClient := s.dynamicClient.Resource(schedGVR).Namespace(ns)
	obj, err := resClient.Get(r.Context(), name, metav1.GetOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_ = unstructured.SetNestedField(obj.Object, false, "spec", "suspend")
	updated, err := resClient.Update(r.Context(), obj, metav1.UpdateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	err := s.dynamicClient.Resource(schedGVR).Namespace(ns).Delete(r.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"message": "Schedule deleted"})
}

func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request) {
	ns := r.URL.Query().Get("namespace")
	var list *unstructured.UnstructuredList
	var err error

	if ns == "" {
		list, err = s.dynamicClient.Resource(policyGVR).List(r.Context(), metav1.ListOptions{})
	} else {
		list, err = s.dynamicClient.Resource(policyGVR).Namespace(ns).List(r.Context(), metav1.ListOptions{})
	}

	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		s.writeJSON(w, http.StatusOK, []interface{}{})
		return
	}
	s.writeJSON(w, http.StatusOK, list.Items)
}

func (s *Server) handleCreatePolicy(w http.ResponseWriter, r *http.Request) {
	var obj unstructured.Unstructured
	if err := json.NewDecoder(r.Body).Decode(&obj.Object); err != nil {
		s.writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	ns := obj.GetNamespace()
	if ns == "" {
		ns = "default"
		obj.SetNamespace(ns)
	}

	obj.SetAPIVersion("mayhem.sh/v1alpha1")
	obj.SetKind("ChaosPolicy")

	created, err := s.dynamicClient.Resource(policyGVR).Namespace(ns).Create(r.Context(), &obj, metav1.CreateOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeletePolicy(w http.ResponseWriter, r *http.Request) {
	ns := r.PathValue("namespace")
	name := r.PathValue("name")

	err := s.dynamicClient.Resource(policyGVR).Namespace(ns).Delete(r.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"message": "Policy deleted"})
}

func (s *Server) handleListNamespaces(w http.ResponseWriter, r *http.Request) {
	list, err := s.kubeClient.CoreV1().Namespaces().List(r.Context(), metav1.ListOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var names []string
	for _, item := range list.Items {
		names = append(names, item.Name)
	}
	s.writeJSON(w, http.StatusOK, names)
}

func (s *Server) handleListWorkloads(w http.ResponseWriter, r *http.Request) {
	ns := r.URL.Query().Get("namespace")
	if ns == "" {
		ns = "default"
	}

	result := map[string][]string{
		"Deployments":  {},
		"StatefulSets": {},
		"DaemonSets":   {},
		"Pods":         {},
	}

	deps, err := s.kubeClient.AppsV1().Deployments(ns).List(r.Context(), metav1.ListOptions{})
	if err == nil {
		for _, d := range deps.Items {
			result["Deployments"] = append(result["Deployments"], d.Name)
		}
	}

	stss, err := s.kubeClient.AppsV1().StatefulSets(ns).List(r.Context(), metav1.ListOptions{})
	if err == nil {
		for _, s := range stss.Items {
			result["StatefulSets"] = append(result["StatefulSets"], s.Name)
		}
	}

	dss, err := s.kubeClient.AppsV1().DaemonSets(ns).List(r.Context(), metav1.ListOptions{})
	if err == nil {
		for _, ds := range dss.Items {
			result["DaemonSets"] = append(result["DaemonSets"], ds.Name)
		}
	}

	pods, err := s.kubeClient.CoreV1().Pods(ns).List(r.Context(), metav1.ListOptions{})
	if err == nil {
		for _, p := range pods.Items {
			result["Pods"] = append(result["Pods"], p.Name)
		}
	}

	s.writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	list, err := s.kubeClient.CoreV1().Events("").List(r.Context(), metav1.ListOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Filter events matching mayhem-controller
	var filtered []corev1.Event
	for _, item := range list.Items {
		if strings.Contains(item.Source.Component, "mayhem") || item.InvolvedObject.Kind == "ChaosExperiment" {
			filtered = append(filtered, item)
		}
	}

	s.writeJSON(w, http.StatusOK, filtered)
}

func (s *Server) handleGetMetrics(w http.ResponseWriter, r *http.Request) {
	exps, err := s.dynamicClient.Resource(expGVR).List(r.Context(), metav1.ListOptions{})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	activeCount := 0
	completedCount := 0
	failedCount := 0
	totalCount := len(exps.Items)

	for _, item := range exps.Items {
		phase, _, _ := unstructured.NestedString(item.Object, "status", "phase")
		switch phase {
		case "Running":
			activeCount++
		case "Completed":
			completedCount++
		case "Failed":
			failedCount++
		}
	}

	stats := map[string]interface{}{
		"totalExperiments":     totalCount,
		"activeExperiments":    activeCount,
		"completedExperiments": completedCount,
		"failedExperiments":    failedCount,
	}

	s.writeJSON(w, http.StatusOK, stats)
}

// Fallback to serve static UI
func (s *Server) handleStaticFiles(w http.ResponseWriter, r *http.Request) {
	assetsFS, err := fs.Sub(distFS, "web/dist")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	fileServer := http.FileServer(http.FS(assetsFS))

	path := r.URL.Path
	if path != "/" {
		// Check if the file exists in the filesystem
		cleaned := strings.TrimPrefix(path, "/")
		f, err := assetsFS.Open(cleaned)
		if err != nil {
			// If not found, rewrite path to "/" to serve index.html for SPA routing
			r.URL.Path = "/"
		} else {
			f.Close()
		}
	}

	fileServer.ServeHTTP(w, r)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade to websocket: %v", err)
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	// Send initial states
	if err := s.sendWSUpdate(ctx, conn); err != nil {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.sendWSUpdate(ctx, conn); err != nil {
				// Client disconnected
				return
			}
		}
	}
}

func (s *Server) sendWSUpdate(ctx context.Context, conn *websocket.Conn) error {
	// Gather experiments
	expsList, err := s.dynamicClient.Resource(expGVR).List(ctx, metav1.ListOptions{})
	var exps []interface{}
	if err == nil && expsList != nil {
		for _, item := range expsList.Items {
			exps = append(exps, item.Object)
		}
	}

	// Gather schedules
	schedsList, err := s.dynamicClient.Resource(schedGVR).List(ctx, metav1.ListOptions{})
	var scheds []interface{}
	if err == nil && schedsList != nil {
		for _, item := range schedsList.Items {
			scheds = append(scheds, item.Object)
		}
	}

	// Gather policies
	policiesList, err := s.dynamicClient.Resource(policyGVR).List(ctx, metav1.ListOptions{})
	var policies []interface{}
	if err == nil && policiesList != nil {
		for _, item := range policiesList.Items {
			policies = append(policies, item.Object)
		}
	}

	// Gather events
	eventsList, err := s.kubeClient.CoreV1().Events("").List(ctx, metav1.ListOptions{})
	var filteredEvents []corev1.Event
	if err == nil && eventsList != nil {
		for _, item := range eventsList.Items {
			if strings.Contains(item.Source.Component, "mayhem") || item.InvolvedObject.Kind == "ChaosExperiment" {
				filteredEvents = append(filteredEvents, item)
			}
		}
	}

	// Calculate stats
	activeCount := 0
	completedCount := 0
	failedCount := 0
	totalCount := len(exps)

	for _, item := range exps {
		objMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		phase, _, _ := unstructured.NestedString(objMap, "status", "phase")
		switch phase {
		case "Running":
			activeCount++
		case "Completed":
			completedCount++
		case "Failed":
			failedCount++
		}
	}

	stats := map[string]interface{}{
		"totalExperiments":     totalCount,
		"activeExperiments":    activeCount,
		"completedExperiments": completedCount,
		"failedExperiments":    failedCount,
	}

	updateMsg := map[string]interface{}{
		"type": "update",
		"payload": map[string]interface{}{
			"stats":       stats,
			"experiments": exps,
			"schedules":   scheds,
			"policies":    policies,
			"events":      filteredEvents,
		},
	}

	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return conn.WriteJSON(updateMsg)
}

// GetEmbeddedDashboardHTML returns a beautiful self-contained HTML/JS dashboard
func GetEmbeddedDashboardHTML() string {
	raw := `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Mayhem Dashboard</title>
    <!-- Outfit Font & Tailwind CSS -->
    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
    <link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;500;600;700&display=swap" rel="stylesheet">
    <script src="https://cdn.tailwindcss.com"></script>
    <script>
        tailwind.config = {
            theme: {
                extend: {
                    fontFamily: {
                        sans: ['Outfit', 'sans-serif'],
                    },
                    colors: {
                        brand: {
                            50: '#fcf3f3',
                            100: '#fae6e6',
                            500: '#e13c3c',
                            600: '#c82828',
                            900: '#5c1010',
                        },
                        dark: {
                            900: '#090a0f',
                            800: '#11131c',
                            700: '#1d2030',
                            600: '#2d3148',
                            300: '#8e96b8',
                        }
                    }
                }
            }
        }
    </script>
    <!-- Custom CSS for Glows/Animations -->
    <style>
        body {
            background-color: #090a0f;
            color: #e2e8f0;
        }
        .glow-red {
            box-shadow: 0 0 20px rgba(225, 60, 60, 0.15);
        }
        .glow-green {
            box-shadow: 0 0 20px rgba(16, 185, 129, 0.15);
        }
        .glass {
            background: rgba(29, 32, 48, 0.65);
            backdrop-filter: blur(12px);
            -webkit-backdrop-filter: blur(12px);
            border: 1px solid rgba(255, 255, 255, 0.05);
        }
        .custom-scrollbar::-webkit-scrollbar {
            width: 6px;
            height: 6px;
        }
        .custom-scrollbar::-webkit-scrollbar-track {
            background: rgba(0, 0, 0, 0.2);
        }
        .custom-scrollbar::-webkit-scrollbar-thumb {
            background: rgba(255, 255, 255, 0.1);
            border-radius: 3px;
        }
        .custom-scrollbar::-webkit-scrollbar-thumb:hover {
            background: rgba(255, 255, 255, 0.2);
        }
    </style>
</head>
<body class="min-h-screen flex flex-col antialiased">
    <!-- Navbar -->
    <nav class="glass border-b border-white/5 py-4 px-6 sticky top-0 z-40">
        <div class="max-w-7xl mx-auto flex justify-between items-center">
            <div class="flex items-center gap-3">
                <div class="w-10 h-10 rounded-xl bg-gradient-to-tr from-brand-600 to-red-400 flex items-center justify-center font-bold text-white text-xl tracking-tight shadow-lg shadow-brand-500/20">
                    M
                </div>
                <div>
                    <h1 class="text-xl font-bold text-white tracking-tight flex items-center gap-1.5">
                        Mayhem <span class="text-xs bg-brand-500/10 text-brand-500 px-2 py-0.5 rounded-full border border-brand-500/20">v0.1</span>
                    </h1>
                    <p class="text-xs text-dark-300">Break production. Safely.</p>
                </div>
            </div>
            <div class="flex items-center gap-4">
                <button onclick="refreshData()" class="px-3 py-1.5 rounded-lg text-sm bg-white/5 hover:bg-white/10 text-white transition flex items-center gap-2">
                    <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 1121.228 10H18.228"></path></svg>
                    Refresh
                </button>
                <div class="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-green-500/10 text-green-400 text-xs border border-green-500/20">
                    <span class="w-2 h-2 rounded-full bg-green-400 animate-pulse"></span>
                    K8s Connected
                </div>
            </div>
        </div>
    </nav>

    <!-- Main Content -->
    <main class="flex-1 max-w-7xl w-full mx-auto p-6 space-y-6">
        <!-- Overview Grid -->
        <div class="grid grid-cols-1 md:grid-cols-4 gap-4">
            <div class="glass p-5 rounded-2xl flex flex-col justify-between">
                <span class="text-dark-300 text-sm font-medium">Active Experiments</span>
                <div class="flex items-baseline justify-between mt-2">
                    <span id="stat-active" class="text-3xl font-bold text-white">0</span>
                    <span class="text-xs text-brand-500 bg-brand-500/10 px-2 py-0.5 rounded border border-brand-500/10">Running</span>
                </div>
            </div>
            <div class="glass p-5 rounded-2xl flex flex-col justify-between">
                <span class="text-dark-300 text-sm font-medium">Completed Experiments</span>
                <div class="flex items-baseline justify-between mt-2">
                    <span id="stat-completed" class="text-3xl font-bold text-emerald-400">0</span>
                    <span class="text-xs text-emerald-400 bg-emerald-500/10 px-2 py-0.5 rounded border border-emerald-500/10">Success</span>
                </div>
            </div>
            <div class="glass p-5 rounded-2xl flex flex-col justify-between">
                <span class="text-dark-300 text-sm font-medium">Failed / Rolledback</span>
                <div class="flex items-baseline justify-between mt-2">
                    <span id="stat-failed" class="text-3xl font-bold text-amber-500">0</span>
                    <span class="text-xs text-amber-500 bg-amber-500/10 px-2 py-0.5 rounded border border-amber-500/10">Recovered</span>
                </div>
            </div>
            <div class="glass p-5 rounded-2xl flex flex-col justify-between">
                <span class="text-dark-300 text-sm font-medium">Total Experiments</span>
                <div class="flex items-baseline justify-between mt-2">
                    <span id="stat-total" class="text-3xl font-bold text-white">0</span>
                    <span class="text-xs text-dark-300 bg-white/5 px-2 py-0.5 rounded border border-white/5">History</span>
                </div>
            </div>
        </div>

        <!-- Dashboard Layout -->
        <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
            <!-- Left 2 Cols: Running/History Tables -->
            <div class="lg:col-span-2 space-y-6">
                <!-- Active Experiments -->
                <div class="glass rounded-2xl overflow-hidden border border-white/5">
                    <div class="p-5 border-b border-white/5 flex justify-between items-center">
                        <h2 class="text-lg font-bold text-white flex items-center gap-2">
                            <span class="w-2.5 h-2.5 rounded-full bg-brand-500 animate-ping"></span>
                            Active Chaos Experiments
                        </h2>
                    </div>
                    <div class="overflow-x-auto custom-scrollbar">
                        <table class="w-full text-left border-collapse">
                            <thead>
                                <tr class="bg-white/5 text-dark-300 text-xs font-semibold uppercase tracking-wider">
                                    <th class="p-4">Name</th>
                                    <th class="p-4">Action</th>
                                    <th class="p-4">Target</th>
                                    <th class="p-4">Duration</th>
                                    <th class="p-4 text-right">Actions</th>
                                </tr>
                            </thead>
                            <tbody id="active-list" class="divide-y divide-white/5 text-sm">
                                <!-- Dynamic -->
                            </tbody>
                        </table>
                    </div>
                </div>

                <!-- Experiment History -->
                <div class="glass rounded-2xl overflow-hidden border border-white/5">
                    <div class="p-5 border-b border-white/5 flex justify-between items-center">
                        <h2 class="text-lg font-bold text-white">Experiment History</h2>
                    </div>
                    <div class="overflow-x-auto custom-scrollbar">
                        <table class="w-full text-left border-collapse">
                            <thead>
                                <tr class="bg-white/5 text-dark-300 text-xs font-semibold uppercase tracking-wider">
                                    <th class="p-4">Name</th>
                                    <th class="p-4">Action</th>
                                    <th class="p-4">Target</th>
                                    <th class="p-4">Phase</th>
                                    <th class="p-4">Message</th>
                                    <th class="p-4 text-right">Delete</th>
                                </tr>
                            </thead>
                            <tbody id="history-list" class="divide-y divide-white/5 text-sm">
                                <!-- Dynamic -->
                            </tbody>
                        </table>
                    </div>
                </div>
            </div>

            <!-- Right 1 Col: Control panel / Create experiment -->
            <div class="space-y-6">
                <!-- Create Chaos Experiment -->
                <div class="glass p-6 rounded-2xl space-y-4 border border-white/5 glow-red">
                    <h2 class="text-lg font-bold text-white flex items-center gap-2">
                        <svg class="w-5 h-5 text-brand-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path></svg>
                        Launch Fault Injection
                    </h2>
                    <form id="create-exp-form" onsubmit="submitExperiment(event)" class="space-y-3">
                        <div>
                            <label class="block text-xs text-dark-300 font-medium mb-1">Experiment Name</label>
                            <input id="exp-name" type="text" required placeholder="e.g. backend-latency-test" class="w-full px-3 py-2 bg-dark-900 border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-brand-500">
                        </div>
                        <div class="grid grid-cols-2 gap-3">
                            <div>
                                <label class="block text-xs text-dark-300 font-medium mb-1">Namespace</label>
                                <select id="exp-ns" onchange="loadWorkloads()" class="w-full px-3 py-2 bg-dark-900 border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-brand-500">
                                    <!-- Dynamic namespaces -->
                                </select>
                            </div>
                            <div>
                                <label class="block text-xs text-dark-300 font-medium mb-1">Target Kind</label>
                                <select id="exp-kind" onchange="loadWorkloads()" class="w-full px-3 py-2 bg-dark-900 border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-brand-500">
                                    <option value="Deployment">Deployment</option>
                                    <option value="StatefulSet">StatefulSet</option>
                                    <option value="DaemonSet">DaemonSet</option>
                                    <option value="Pod">Pod</option>
                                    <option value="Namespace">Namespace</option>
                                </select>
                            </div>
                        </div>
                        <div>
                            <label class="block text-xs text-dark-300 font-medium mb-1">Target Workload Name</label>
                            <select id="exp-target-name" class="w-full px-3 py-2 bg-dark-900 border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-brand-500">
                                <!-- Dynamic workloads -->
                            </select>
                        </div>
                        <div class="grid grid-cols-2 gap-3">
                            <div>
                                <label class="block text-xs text-dark-300 font-medium mb-1">Action Type</label>
                                <select id="exp-action" class="w-full px-3 py-2 bg-dark-900 border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-brand-500">
                                    <option value="PodKill">PodKill</option>
                                    <option value="CPUStress">CPU Stress</option>
                                    <option value="MemoryStress">Memory Stress</option>
                                    <option value="NetworkLatency">Network Latency</option>
                                    <option value="PacketLoss">Packet Loss</option>
                                    <option value="DNSFailure">DNS Failure</option>
                                    <option value="DiskStress">Disk Stress</option>
                                    <option value="NodeCordon">Node Cordon</option>
                                    <option value="NodeDrain">Node Drain</option>
                                </select>
                            </div>
                            <div>
                                <label class="block text-xs text-dark-300 font-medium mb-1">Duration</label>
                                <input id="exp-duration" type="text" required value="30s" placeholder="e.g. 60s, 2m" class="w-full px-3 py-2 bg-dark-900 border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-brand-500">
                            </div>
                        </div>

                        <!-- Advanced/Actions configs based on selection (simple input for now) -->
                        <div class="border-t border-white/5 pt-3 mt-3">
                            <h3 class="text-xs font-semibold text-white mb-2">Parameters (Optional)</h3>
                            <div class="grid grid-cols-2 gap-2 text-xs">
                                <div>
                                    <label class="block text-dark-300 mb-1">CPU Load (%)</label>
                                    <input id="cfg-cpu-load" type="number" placeholder="80" class="w-full px-2 py-1 bg-dark-900 border border-white/10 rounded text-white focus:outline-none">
                                </div>
                                <div>
                                    <label class="block text-dark-300 mb-1">Memory Size</label>
                                    <input id="cfg-mem-size" type="text" placeholder="128M" class="w-full px-2 py-1 bg-dark-900 border border-white/10 rounded text-white focus:outline-none">
                                </div>
                                <div>
                                    <label class="block text-dark-300 mb-1">Network Latency</label>
                                    <input id="cfg-latency" type="text" placeholder="100ms" class="w-full px-2 py-1 bg-dark-900 border border-white/10 rounded text-white focus:outline-none">
                                </div>
                                <div>
                                    <label class="block text-dark-300 mb-1">Max Affected Pods</label>
                                    <input id="cfg-max-pods" type="text" value="1" placeholder="1" class="w-full px-2 py-1 bg-dark-900 border border-white/10 rounded text-white focus:outline-none">
                                </div>
                            </div>
                        </div>

                        <button type="submit" class="w-full py-2.5 bg-brand-500 hover:bg-brand-600 text-white rounded-lg font-bold text-sm tracking-wide transition shadow-lg shadow-brand-500/20 mt-4">
                            INJECT CHAOS
                        </button>
                    </form>
                </div>

                <!-- Cluster Safety Policies -->
                <div class="glass p-5 rounded-2xl space-y-4 border border-white/5">
                    <h2 class="text-lg font-bold text-white flex items-center gap-2">
                        <svg class="w-5 h-5 text-emerald-400" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"></path></svg>
                        Safety Policies
                    </h2>
                    <div id="policies-list" class="space-y-2 text-sm text-dark-300">
                        <!-- Dynamic -->
                    </div>
                </div>
            </div>
        </div>
    </main>

    <!-- Footer -->
    <footer class="glass border-t border-white/5 py-6 px-6 text-center text-xs text-dark-300">
        <div class="max-w-7xl mx-auto flex justify-between items-center">
            <span>Mayhem Chaos Engineering Platform &copy; 2026</span>
            <div class="flex gap-4">
                <a href="#" class="hover:text-white transition">Documentation</a>
                <a href="#" class="hover:text-white transition">GitHub</a>
            </div>
        </div>
    </footer>

    <!-- JS Logic -->
    <script>
        const API_BASE = "";

        async function fetchAPI(endpoint, opts = {}) {
            try {
                const res = await fetch(BACKTICK${API_BASE}${endpoint}BACKTICK, opts);
                if (!res.ok) {
                    const errData = await res.json();
                    throw new Error(errData.error || 'Server error');
                }
                return await res.json();
            } catch (err) {
                alert(BACKTICKError: ${err.message}BACKTICK);
                console.error(err);
            }
        }

        async function refreshData() {
            await Promise.all([
                loadStats(),
                loadExperiments(),
                loadPolicies(),
                loadNamespaces()
            ]);
        }

        async function loadStats() {
            const data = await fetchAPI('/api/metrics');
            if (data) {
                document.getElementById('stat-active').textContent = data.activeExperiments;
                document.getElementById('stat-completed').textContent = data.completedExperiments;
                document.getElementById('stat-failed').textContent = data.failedExperiments;
                document.getElementById('stat-total').textContent = data.totalExperiments;
            }
        }

        async function loadExperiments() {
            const items = await fetchAPI('/api/experiments');
            if (!items) return;

            const activeList = document.getElementById('active-list');
            const historyList = document.getElementById('history-list');

            activeList.innerHTML = '';
            historyList.innerHTML = '';

            let hasActive = false;

            items.forEach(item => {
                const name = item.metadata.name;
                const ns = item.metadata.namespace;
                const action = item.spec.action.type;
                const duration = item.spec.action.duration;
                const kind = item.spec.target.kind;
                const targetName = item.spec.target.name || '(all)';
                const phase = item.status?.phase || 'Pending';
                const message = item.status?.message || '';

                if (phase === 'Running' || phase === 'Pending' || phase === 'Validating' || phase === 'Rollback') {
                    hasActive = true;
                    activeList.innerHTML += BACKTICK
                        <tr class="hover:bg-white/5 transition">
                            <td class="p-4 font-semibold text-white">${name}</td>
                            <td class="p-4"><span class="bg-brand-500/10 text-brand-500 border border-brand-500/10 px-2 py-0.5 rounded text-xs">${action}</span></td>
                            <td class="p-4 text-dark-300 font-mono">${kind}/${targetName} (${ns})</td>
                            <td class="p-4 text-dark-300">${duration}</td>
                            <td class="p-4 text-right">
                                <button onclick="stopExperiment('${ns}', '${name}')" class="px-3 py-1 bg-amber-500/10 text-amber-500 hover:bg-amber-500/20 border border-amber-500/20 rounded text-xs transition">
                                    STOP / ROLLBACK
                                </button>
                            </td>
                        </tr>
                    BACKTICK;
                } else {
                    let phaseClass = 'text-dark-300';
                    if (phase === 'Completed') phaseClass = 'text-emerald-400 bg-emerald-500/10 border-emerald-500/10';
                    if (phase === 'Failed') phaseClass = 'text-red-400 bg-red-500/10 border-red-500/10';

                    historyList.innerHTML += BACKTICK
                        <tr class="hover:bg-white/5 transition">
                            <td class="p-4 font-semibold text-white">${name}</td>
                            <td class="p-4"><span class="bg-white/5 px-2 py-0.5 rounded text-xs">${action}</span></td>
                            <td class="p-4 text-dark-300 font-mono text-xs">${kind}/${targetName} (${ns})</td>
                            <td class="p-4"><span class="border px-2 py-0.5 rounded text-xs ${phaseClass}">${phase}</span></td>
                            <td class="p-4 text-dark-300 text-xs truncate max-w-xs" title="${message}">${message}</td>
                            <td class="p-4 text-right">
                                <button onclick="deleteExperiment('${ns}', '${name}')" class="text-dark-300 hover:text-red-400 transition">
                                    <svg class="w-4 h-4 inline" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"></path></svg>
                                </button>
                            </td>
                        </tr>
                    BACKTICK;
                }
            });

            if (!hasActive) {
                activeList.innerHTML = BACKTICK<tr><td colspan="5" class="p-6 text-center text-dark-300 italic">No running chaos experiments</td></tr>BACKTICK;
            }
        }

        async function loadPolicies() {
            const items = await fetchAPI('/api/policies');
            const list = document.getElementById('policies-list');
            list.innerHTML = '';
            if (!items || items.length === 0) {
                list.innerHTML = '<p class="text-xs italic text-dark-300">No active safety policies. Danger zone!</p>';
                return;
            }
            items.forEach(p => {
                const name = p.metadata.name;
                const ns = p.metadata.namespace;
                const rules = p.spec.safety?.forbiddenNamespaces?.join(', ') || 'None';
                list.innerHTML += BACKTICK
                    <div class="p-3 bg-white/5 rounded-lg border border-white/5">
                        <div class="flex justify-between items-center font-semibold text-white">
                            <span>${name}</span>
                            <span class="text-xs text-dark-300">${ns}</span>
                        </div>
                        <p class="text-xs text-dark-300 mt-1">Forbidden NS: <span class="text-brand-500">${rules}</span></p>
                    </div>
                BACKTICK;
            });
        }

        async function loadNamespaces() {
            const names = await fetchAPI('/api/cluster/namespaces');
            if (names) {
                const select = document.getElementById('exp-ns');
                select.innerHTML = '';
                names.forEach(name => {
                    const opt = document.createElement('option');
                    opt.value = name;
                    opt.textContent = name;
                    if (name === 'default') opt.selected = true;
                    select.appendChild(opt);
                });
                await loadWorkloads();
            }
        }

        async function loadWorkloads() {
            const ns = document.getElementById('exp-ns').value;
            const kind = document.getElementById('exp-kind').value;
            const select = document.getElementById('exp-target-name');
            select.innerHTML = '<option value="">-- Select Workload --</option>';

            if (kind === 'Namespace') {
                select.innerHTML = '<option value="all-workloads">(Entire Namespace)</option>';
                return;
            }

            const data = await fetchAPI(BACKTICK/api/cluster/workloads?namespace=${ns}BACKTICK);
            if (data) {
                let list = [];
                if (kind === 'Deployment') list = data.Deployments;
                if (kind === 'StatefulSet') list = data.StatefulSets;
                if (kind === 'DaemonSet') list = data.DaemonSets;
                if (kind === 'Pod') list = data.Pods;

                list.forEach(name => {
                    const opt = document.createElement('option');
                    opt.value = name;
                    opt.textContent = name;
                    select.appendChild(opt);
                });
            }
        }

        async function stopExperiment(ns, name) {
            if (confirm(BACKTICKAre you sure you want to stop/rollback ${name}?BACKTICK)) {
                await fetchAPI(BACKTICK/api/experiments/${ns}/${name}/stopBACKTICK, { method: 'POST' });
                await refreshData();
            }
        }

        async function deleteExperiment(ns, name) {
            if (confirm(BACKTICKAre you sure you want to delete history for ${name}?BACKTICK)) {
                await fetchAPI(BACKTICK/api/experiments/${ns}/${name}BACKTICK, { method: 'DELETE' });
                await refreshData();
            }
        }

        async function submitExperiment(e) {
            e.preventDefault();
            const name = document.getElementById('exp-name').value;
            const ns = document.getElementById('exp-ns').value;
            const kind = document.getElementById('exp-kind').value;
            let targetName = document.getElementById('exp-target-name').value;
            if (targetName === 'all-workloads') targetName = '';
            const action = document.getElementById('exp-action').value;
            const duration = document.getElementById('exp-duration').value;
            const maxPods = document.getElementById('cfg-max-pods').value;

            const config = {};
            const cpuLoad = parseInt(document.getElementById('cfg-cpu-load').value);
            if (cpuLoad) config.cpuLoad = cpuLoad;
            const memSize = document.getElementById('cfg-mem-size').value;
            if (memSize) config.memorySize = memSize;
            const latency = document.getElementById('cfg-latency').value;
            if (latency) config.latency = latency;

            const payload = {
                metadata: { name, namespace: ns },
                spec: {
                    target: { kind, name: targetName, namespace: ns },
                    action: { type: action, duration, config },
                    safety: { maxAffectedPods: maxPods }
                }
            };

            const res = await fetchAPI('/api/experiments', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload)
            });

            if (res) {
                document.getElementById('create-exp-form').reset();
                await refreshData();
            }
        }

        // Initialize on load
        window.addEventListener('DOMContentLoaded', () => {
            refreshData();
            setInterval(refreshData, 3000); // Auto-refresh every 3s
        });
    </script>
</body>
</html>`
	return strings.ReplaceAll(raw, "BACKTICK", "`")
}
