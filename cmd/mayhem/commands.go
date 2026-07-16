package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"mayhem/internal/dashboard"
)

var gvr = schema.GroupVersionResource{
	Group:    "mayhem.sh",
	Version:  "v1alpha1",
	Resource: "chaosexperiments",
}

func handleApply(client dynamic.Interface, args []string) {
	cmdFlags := flag.NewFlagSet("apply", flag.ExitOnError)
	file := cmdFlags.String("f", "", "Filename to apply")
	cmdFlags.Parse(args)

	if *file == "" {
		fmt.Fprintln(os.Stderr, "Error: -f <filename> is required")
		os.Exit(1)
	}

	data, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}

	dec := yaml.NewDecodingSerializer(unstructured.UnstructuredJSONScheme)
	obj := &unstructured.Unstructured{}
	_, _, err = dec.Decode(data, nil, obj)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing YAML: %v\n", err)
		os.Exit(1)
	}

	ns := obj.GetNamespace()
	if ns == "" {
		ns = namespace
	}

	kind := obj.GetKind()
	var resourceGVR schema.GroupVersionResource
	switch kind {
	case "ChaosExperiment":
		resourceGVR = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaosexperiments"}
	case "ChaosTemplate":
		resourceGVR = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaostemplates"}
	case "ChaosSchedule":
		resourceGVR = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaosschedules"}
	case "ChaosPolicy":
		resourceGVR = schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaospolicies"}
	default:
		fmt.Fprintf(os.Stderr, "Unsupported resource Kind %q\n", kind)
		os.Exit(1)
	}

	resClient := client.Resource(resourceGVR).Namespace(ns)
	_, err = resClient.Create(context.Background(), obj, metav1.CreateOptions{})
	if err != nil {
		if apierrors.IsAlreadyExists(err) {
			curr, getErr := resClient.Get(context.Background(), obj.GetName(), metav1.GetOptions{})
			if getErr != nil {
				fmt.Fprintf(os.Stderr, "Error retrieving current resource: %v\n", getErr)
				os.Exit(1)
			}
			obj.SetResourceVersion(curr.GetResourceVersion())
			_, updateErr := resClient.Update(context.Background(), obj, metav1.UpdateOptions{})
			if updateErr != nil {
				fmt.Fprintf(os.Stderr, "Error updating resource: %v\n", updateErr)
				os.Exit(1)
			}
			fmt.Printf("%s.%s/%s configured\n", strings.ToLower(kind), resourceGVR.Group, obj.GetName())
		} else {
			fmt.Fprintf(os.Stderr, "Error creating resource: %v\n", err)
			os.Exit(1)
		}
	} else {
		fmt.Printf("%s.%s/%s created\n", strings.ToLower(kind), resourceGVR.Group, obj.GetName())
	}
}

func handleDelete(client dynamic.Interface, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: name is required")
		os.Exit(1)
	}
	name := args[0]
	resClient := client.Resource(gvr).Namespace(namespace)
	err := resClient.Delete(context.Background(), name, metav1.DeleteOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			fmt.Printf("chaosexperiment.mayhem.sh %q not found\n", name)
			return
		}
		fmt.Fprintf(os.Stderr, "Error deleting resource: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("chaosexperiment.mayhem.sh/%s deleted\n", name)
}

func handleStop(client dynamic.Interface, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: name is required")
		os.Exit(1)
	}
	name := args[0]
	resClient := client.Resource(gvr).Namespace(namespace)
	obj, err := resClient.Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting resource: %v\n", err)
		os.Exit(1)
	}

	// Update Phase in Status to Rollback
	_ = unstructured.SetNestedField(obj.Object, "Rollback", "status", "phase")
	_ = unstructured.SetNestedField(obj.Object, "Stopped by user", "status", "message")

	_, err = resClient.UpdateStatus(context.Background(), obj, metav1.UpdateOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error stopping experiment: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("chaosexperiment.mayhem.sh/%s stopped (initiating rollback)\n", name)
}

func handleHistory(client dynamic.Interface, args []string) {
	resClient := client.Resource(gvr).Namespace(namespace)
	list, err := resClient.List(context.Background(), metav1.ListOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing resources: %v\n", err)
		os.Exit(1)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAME\tACTION\tTARGET\tPHASE\tSTART TIME\tMESSAGE")

	for _, item := range list.Items {
		name := item.GetName()
		actionType, _, _ := unstructured.NestedString(item.Object, "spec", "action", "type")
		targetKind, _, _ := unstructured.NestedString(item.Object, "spec", "target", "kind")
		targetName, _, _ := unstructured.NestedString(item.Object, "spec", "target", "name")
		phase, _, _ := unstructured.NestedString(item.Object, "status", "phase")
		if phase == "" {
			phase = "Pending"
		}
		startTime, _, _ := unstructured.NestedString(item.Object, "status", "startTime")
		msg, _, _ := unstructured.NestedString(item.Object, "status", "message")

		targetStr := fmt.Sprintf("%s/%s", targetKind, targetName)
		if targetName == "" {
			targetStr = targetKind
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", name, actionType, targetStr, phase, startTime, msg)
	}
	w.Flush()
}

func handleCreate(client dynamic.Interface, args []string) {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Error: action type is required (e.g. podkill, cpustress)\n")
		os.Exit(1)
	}
	actionType := args[0]

	cmdFlags := flag.NewFlagSet("create", flag.ExitOnError)
	name := cmdFlags.String("name", "", "Name of the experiment")
	targetKind := cmdFlags.String("target-kind", "Pod", "Target kind (Deployment, Pod, StatefulSet, DaemonSet, Namespace)")
	targetName := cmdFlags.String("target-name", "", "Target resource name")
	duration := cmdFlags.String("duration", "30s", "Fault injection duration")
	maxPods := cmdFlags.String("max-pods", "1", "Maximum affected pods (number or percentage)")
	cmdFlags.Parse(args[1:])

	if *name == "" {
		fmt.Fprintln(os.Stderr, "Error: --name is required")
		os.Exit(1)
	}
	if *targetName == "" && *targetKind != "Namespace" {
		fmt.Fprintln(os.Stderr, "Error: --target-name is required unless target-kind is Namespace")
		os.Exit(1)
	}

	// Map CLI action types to Go constants
	resolvedAction := ""
	switch actionType {
	case "podkill":
		resolvedAction = "PodKill"
	case "cpustress":
		resolvedAction = "CPUStress"
	case "memstress":
		resolvedAction = "MemoryStress"
	case "diskstress":
		resolvedAction = "DiskStress"
	case "latency":
		resolvedAction = "NetworkLatency"
	case "loss":
		resolvedAction = "PacketLoss"
	case "dns":
		resolvedAction = "DNSFailure"
	case "cordon":
		resolvedAction = "NodeCordon"
	case "drain":
		resolvedAction = "NodeDrain"
	default:
		fmt.Fprintf(os.Stderr, "Error: unsupported action type %q\n", actionType)
		os.Exit(1)
	}

	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "mayhem.sh/v1alpha1",
			"kind":       "ChaosExperiment",
			"metadata": map[string]interface{}{
				"name":      *name,
				"namespace": namespace,
			},
			"spec": map[string]interface{}{
				"target": map[string]interface{}{
					"kind":      *targetKind,
					"name":      *targetName,
					"namespace": namespace,
				},
				"action": map[string]interface{}{
					"type":     resolvedAction,
					"duration": *duration,
				},
				"safety": map[string]interface{}{
					"maxAffectedPods": *maxPods,
				},
			},
		},
	}

	resClient := client.Resource(gvr).Namespace(namespace)
	_, err := resClient.Create(context.Background(), obj, metav1.CreateOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating experiment: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("chaosexperiment.mayhem.sh/%s created and started\n", *name)
}

func handleTemplate(client dynamic.Interface, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: mayhem template [list | describe <name> | delete <name>]")
		os.Exit(1)
	}
	subcmd := args[0]
	templateGVR := schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaostemplates"}
	resClient := client.Resource(templateGVR).Namespace(namespace)

	switch subcmd {
	case "list":
		list, err := resClient.List(context.Background(), metav1.ListOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error listing templates: %v\n", err)
			os.Exit(1)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "NAME\tACTION\tTARGET")
		for _, item := range list.Items {
			name := item.GetName()
			actionType, _, _ := unstructured.NestedString(item.Object, "spec", "experimentSpec", "action", "type")
			targetKind, _, _ := unstructured.NestedString(item.Object, "spec", "experimentSpec", "target", "kind")
			fmt.Fprintf(w, "%s\t%s\t%s\n", name, actionType, targetKind)
		}
		w.Flush()

	case "describe":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: template name is required")
			os.Exit(1)
		}
		name := args[1]
		obj, err := resClient.Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting template: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Name:        %s\n", obj.GetName())
		fmt.Printf("Namespace:   %s\n", obj.GetNamespace())
		actionType, _, _ := unstructured.NestedString(obj.Object, "spec", "experimentSpec", "action", "type")
		actionDur, _, _ := unstructured.NestedString(obj.Object, "spec", "experimentSpec", "action", "duration")
		fmt.Printf("Action Type: %s (Duration: %s)\n", actionType, actionDur)
		targetKind, _, _ := unstructured.NestedString(obj.Object, "spec", "experimentSpec", "target", "kind")
		fmt.Printf("Target Kind: %s\n", targetKind)

	case "delete":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: template name is required")
			os.Exit(1)
		}
		name := args[1]
		err := resClient.Delete(context.Background(), name, metav1.DeleteOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error deleting template: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("chaostemplate.mayhem.sh/%s deleted\n", name)

	default:
		fmt.Fprintf(os.Stderr, "Unknown sub-command: %q\n", subcmd)
		os.Exit(1)
	}
}

func handleSchedule(client dynamic.Interface, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: mayhem schedule [list | describe <name> | pause <name> | resume <name> | delete <name>]")
		os.Exit(1)
	}
	subcmd := args[0]
	schedGVR := schema.GroupVersionResource{Group: "mayhem.sh", Version: "v1alpha1", Resource: "chaosschedules"}
	resClient := client.Resource(schedGVR).Namespace(namespace)

	switch subcmd {
	case "list":
		list, err := resClient.List(context.Background(), metav1.ListOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error listing schedules: %v\n", err)
			os.Exit(1)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "NAME\tCRON\tSUSPEND\tLAST SCHEDULED\tMESSAGE")
		for _, item := range list.Items {
			name := item.GetName()
			cron, _, _ := unstructured.NestedString(item.Object, "spec", "schedule")
			suspend, _, _ := unstructured.NestedBool(item.Object, "spec", "suspend")
			lastScheduled, _, _ := unstructured.NestedString(item.Object, "status", "lastScheduledTime")
			msg, _, _ := unstructured.NestedString(item.Object, "status", "message")
			fmt.Fprintf(w, "%s\t%s\t%v\t%s\t%s\n", name, cron, suspend, lastScheduled, msg)
		}
		w.Flush()

	case "describe":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: schedule name is required")
			os.Exit(1)
		}
		name := args[1]
		obj, err := resClient.Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting schedule: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Name:        %s\n", obj.GetName())
		cron, _, _ := unstructured.NestedString(obj.Object, "spec", "schedule")
		suspend, _, _ := unstructured.NestedBool(obj.Object, "spec", "suspend")
		concurrency, _, _ := unstructured.NestedString(obj.Object, "spec", "concurrencyPolicy")
		lastScheduled, _, _ := unstructured.NestedString(obj.Object, "status", "lastScheduledTime")
		fmt.Printf("Cron:        %s\n", cron)
		fmt.Printf("Suspend:     %v\n", suspend)
		fmt.Printf("Concurrency: %s\n", concurrency)
		fmt.Printf("Last Run:    %s\n", lastScheduled)

	case "pause":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: schedule name is required")
			os.Exit(1)
		}
		name := args[1]
		obj, err := resClient.Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting schedule: %v\n", err)
			os.Exit(1)
		}
		_ = unstructured.SetNestedField(obj.Object, true, "spec", "suspend")
		_, err = resClient.Update(context.Background(), obj, metav1.UpdateOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error pausing schedule: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("chaosschedule.mayhem.sh/%s paused\n", name)

	case "resume":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: schedule name is required")
			os.Exit(1)
		}
		name := args[1]
		obj, err := resClient.Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting schedule: %v\n", err)
			os.Exit(1)
		}
		_ = unstructured.SetNestedField(obj.Object, false, "spec", "suspend")
		_, err = resClient.Update(context.Background(), obj, metav1.UpdateOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error resuming schedule: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("chaosschedule.mayhem.sh/%s resumed\n", name)

	case "delete":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: schedule name is required")
			os.Exit(1)
		}
		name := args[1]
		err := resClient.Delete(context.Background(), name, metav1.DeleteOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error deleting schedule: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("chaosschedule.mayhem.sh/%s deleted\n", name)

	default:
		fmt.Fprintf(os.Stderr, "Unknown sub-command: %q\n", subcmd)
		os.Exit(1)
	}
}

func handleDashboard(config *rest.Config, args []string) {
	cmdFlags := flag.NewFlagSet("dashboard", flag.ExitOnError)
	port := cmdFlags.Int("port", 8082, "Port to run the dashboard server on")
	cmdFlags.Parse(args)

	srv, err := dashboard.NewServer(config, *port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing dashboard server: %v\n", err)
		os.Exit(1)
	}

	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Error starting dashboard server: %v\n", err)
		os.Exit(1)
	}
}


