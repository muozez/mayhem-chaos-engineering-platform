package engine

import (
	"fmt"
	"mayhem/pkg/api/v1alpha1"
)

// GetActionHandler returns the corresponding ChaosAction implementation for the given type.
func GetActionHandler(actionType v1alpha1.ActionType) (ChaosAction, error) {
	switch actionType {
	case v1alpha1.ActionPodKill:
		return &PodKillAction{}, nil
	case v1alpha1.ActionCPUStress:
		return &CPUStressAction{}, nil
	case v1alpha1.ActionMemoryStress:
		return &MemoryStressAction{}, nil
	case v1alpha1.ActionDiskStress:
		return &DiskStressAction{}, nil
	case v1alpha1.ActionNetworkLatency:
		return &NetworkLatencyAction{}, nil
	case v1alpha1.ActionPacketLoss:
		return &PacketLossAction{}, nil
	case v1alpha1.ActionDNSFailure:
		return &DNSFailureAction{}, nil
	case v1alpha1.ActionNodeCordon:
		return &NodeCordonAction{}, nil
	case v1alpha1.ActionNodeDrain:
		return &NodeDrainAction{}, nil
	default:
		return nil, fmt.Errorf("unsupported action type %q", actionType)
	}
}
