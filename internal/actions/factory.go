package actions

import (
	"fmt"
	"mayhem/api/v1alpha1"
	"mayhem/internal/actions/network"
	"mayhem/internal/actions/node"
	"mayhem/internal/actions/podkill"
	"mayhem/internal/actions/stress"
)

// GetActionHandler returns the corresponding Action implementation for the given type.
func GetActionHandler(actionType v1alpha1.ActionType) (Action, error) {
	switch actionType {
	case v1alpha1.ActionPodKill:
		return &podkill.PodKillAction{}, nil
	case v1alpha1.ActionCPUStress:
		return &stress.CPUStressAction{}, nil
	case v1alpha1.ActionMemoryStress:
		return &stress.MemoryStressAction{}, nil
	case v1alpha1.ActionDiskStress:
		return &stress.DiskStressAction{}, nil
	case v1alpha1.ActionNetworkLatency:
		return &network.NetworkLatencyAction{}, nil
	case v1alpha1.ActionPacketLoss:
		return &network.PacketLossAction{}, nil
	case v1alpha1.ActionDNSFailure:
		return &network.DNSFailureAction{}, nil
	case v1alpha1.ActionNodeCordon:
		return &node.NodeCordonAction{}, nil
	case v1alpha1.ActionNodeDrain:
		return &node.NodeDrainAction{}, nil
	default:
		return nil, fmt.Errorf("unsupported action type %q", actionType)
	}
}
