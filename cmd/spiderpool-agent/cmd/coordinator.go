// Copyright 2022 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"fmt"

	"github.com/go-openapi/runtime/middleware"
	"go.uber.org/zap"
	"k8s.io/utils/ptr"

	"github.com/spidernet-io/spiderpool/api/v1/agent/models"
	"github.com/spidernet-io/spiderpool/api/v1/agent/server/restapi/daemonset"
	"github.com/spidernet-io/spiderpool/pkg/constant"
	"github.com/spidernet-io/spiderpool/pkg/coordinatormanager"
	spiderpoolv2beta1 "github.com/spidernet-io/spiderpool/pkg/k8s/apis/spiderpool.spidernet.io/v2beta1"
	"github.com/spidernet-io/spiderpool/pkg/logutils"
)

var unixGetCoordinatorConfig = &_unixGetCoordinatorConfig{}

type _unixGetCoordinatorConfig struct{}

// Handle handles Get requests for /coordinator/config.
func (g *_unixGetCoordinatorConfig) Handle(params daemonset.GetCoordinatorConfigParams) middleware.Responder {
	ctx := params.HTTPRequest.Context()
	crdClient := agentContext.CRDManager.GetClient()
	podClient := agentContext.PodManager

	var coordList spiderpoolv2beta1.SpiderCoordinatorList
	if err := crdClient.List(ctx, &coordList); err != nil {
		return daemonset.NewGetCoordinatorConfigFailure().WithPayload(models.Error(err.Error()))
	}

	if len(coordList.Items) == 0 {
		return daemonset.NewGetCoordinatorConfigFailure().WithPayload(models.Error("coordinator config not found"))
	}
	coord := coordList.Items[0]

	if coord.Status.Phase != coordinatormanager.Synced {
		return daemonset.NewGetCoordinatorConfigFailure().WithPayload(models.Error(fmt.Sprintf("spidercoordinator: %s no ready", coord.Name)))
	}

	logger := logutils.Logger.Named("CoordinatorConfig").With(
		zap.String("PodNamespace", params.GetCoordinatorConfig.PodNamespace),
		zap.String("PodName", params.GetCoordinatorConfig.PodName),
	)

	pod, err := podClient.GetPodByName(ctx, params.GetCoordinatorConfig.PodNamespace, params.GetCoordinatorConfig.PodName, constant.UseCache)
	if err != nil {
		pod = nil
		logger.Warn("failed to get Pod, so annotation ipam.spidernet.io/default-route-nic is unavailable and SpiderCoordinator spec.podDefaultRouteNIC will be used",
			zap.Error(err))
	}

	var prefix string
	if coord.Spec.PodMACPrefix != nil {
		prefix = *coord.Spec.PodMACPrefix
	}

	var nic string
	if coord.Spec.PodDefaultRouteNIC != nil {
		nic = *coord.Spec.PodDefaultRouteNIC
	}

	var vethLinkAddress string
	if coord.Spec.VethLinkAddress != nil {
		vethLinkAddress = *coord.Spec.VethLinkAddress
	}
	var vethMTU int64
	if coord.Spec.VethMTU != nil {
		vethMTU = int64(*coord.Spec.VethMTU)
	}

	if pod != nil {
		defaultRouteNic, ok := pod.Annotations[constant.AnnoDefaultRouteInterface]
		if ok {
			nic = defaultRouteNic
		}
	}

	config := &models.CoordinatorConfig{
		Mode:               coord.Spec.Mode,
		OverlayPodCIDR:     coord.Status.OverlayPodCIDR,
		ServiceCIDR:        coord.Status.ServiceCIDR,
		HijackCIDR:         coord.Spec.HijackCIDR,
		PolicyRoutes:       convertCoordinatorPolicyRoutes(coord.Spec.PolicyRoutes),
		PodMACPrefix:       prefix,
		TunePodRoutes:      coord.Spec.TunePodRoutes,
		PodDefaultRouteNIC: nic,
		VethLinkAddress:    vethLinkAddress,
		VethMTU:            vethMTU,
		HostRuleTable:      int64(*coord.Spec.HostRuleTable),
		PodRPFilter:        int64(ptr.Deref(coord.Spec.PodRPFilter, 0)),
		TxQueueLen:         int64(*coord.Spec.TxQueueLen),
	}

	if config.OverlayPodCIDR == nil {
		config.OverlayPodCIDR = []string{}
	}
	if config.ServiceCIDR == nil {
		config.OverlayPodCIDR = []string{}
	}

	return daemonset.NewGetCoordinatorConfigOK().WithPayload(config)
}

func convertCoordinatorPolicyRoutes(routes []spiderpoolv2beta1.Route) []*models.CoordinatorRoute {
	if len(routes) == 0 {
		return nil
	}

	result := make([]*models.CoordinatorRoute, 0, len(routes))
	for idx := range routes {
		result = append(result, &models.CoordinatorRoute{
			Dst: routes[idx].Dst,
			Gw:  routes[idx].Gw,
		})
	}
	return result
}
