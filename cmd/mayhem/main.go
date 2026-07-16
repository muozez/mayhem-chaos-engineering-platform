package main

import (
	"flag"
	"fmt"
	"os"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/tools/clientcmd"
)

var (
	kubeconfig string
	namespace  string
)

func main() {
	// Parse global flags
	flag.StringVar(&kubeconfig, "kubeconfig", "", "Path to the kubeconfig file (default: $HOME/.kube/config)")
	flag.StringVar(&namespace, "namespace", "default", "Kubernetes namespace (default: default)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage of mayhem:\n")
		fmt.Fprintf(os.Stderr, "  mayhem [global flags] <command> [command flags/args]\n\n")
		fmt.Fprintf(os.Stderr, "Commands:\n")
		fmt.Fprintf(os.Stderr, "  apply -f <file>     Apply a configuration file (Experiment, Template, Schedule, Policy)\n")
		fmt.Fprintf(os.Stderr, "  create <action>     Create and run a ChaosExperiment\n")
		fmt.Fprintf(os.Stderr, "  delete <name>       Delete a ChaosExperiment\n")
		fmt.Fprintf(os.Stderr, "  stop <name>         Stop a running ChaosExperiment\n")
		fmt.Fprintf(os.Stderr, "  history             View execution history of experiments\n")
		fmt.Fprintf(os.Stderr, "  template <subcmd>   Manage templates (list, describe, delete)\n")
		fmt.Fprintf(os.Stderr, "  schedule <subcmd>   Manage schedules (list, describe, pause, resume, delete)\n")
		fmt.Fprintf(os.Stderr, "  dashboard [--port P] Start the web dashboard (default port 8082)\n\n")
		fmt.Fprintf(os.Stderr, "Global Flags:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	cmd := args[0]
	// Resolve kubeconfig path if not specified
	if kubeconfig == "" {
		if home := os.Getenv("HOME"); home != "" {
			kubeconfig = home + "/.kube/config"
		} else {
			kubeconfig = os.Getenv("KUBECONFIG")
		}
	}

	// Build client config
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error building kubeconfig: %v (make sure minikube or your cluster is running)\n", err)
		os.Exit(1)
	}

	// Create dynamic client
	client, err := dynamic.NewForConfig(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating dynamic client: %v\n", err)
		os.Exit(1)
	}

	switch cmd {
	case "apply":
		handleApply(client, args[1:])
	case "create":
		handleCreate(client, args[1:])
	case "delete":
		handleDelete(client, args[1:])
	case "stop":
		handleStop(client, args[1:])
	case "history":
		handleHistory(client, args[1:])
	case "template":
		handleTemplate(client, args[1:])
	case "schedule":
		handleSchedule(client, args[1:])
	case "dashboard":
		handleDashboard(config, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %q\n", cmd)
		flag.Usage()
		os.Exit(1)
	}
}

