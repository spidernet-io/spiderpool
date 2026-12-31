// Copyright 2026 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package multuscniconfig

import (
	"context"
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"
	"go.uber.org/zap"
	"k8s.io/utils/ptr"

	"github.com/spidernet-io/spiderpool/pkg/constant"
	spiderpoolv2beta1 "github.com/spidernet-io/spiderpool/pkg/k8s/apis/spiderpool.spidernet.io/v2beta1"
	"github.com/spidernet-io/spiderpool/pkg/logutils"
)

var _ = Describe("SpiderMultusConfig podRPFilter", Label("spidermultusconfig", "unittest"), func() {
	// Without the key the coordinator plugin uses the value of the SpiderCoordinator.
	DescribeTable("renders spec.coordinator.podRPFilter only when it is set",
		func(coordinatorSpec *spiderpoolv2beta1.CoordinatorSpec, expected types.GomegaMatcher) {
			smc := &spiderpoolv2beta1.SpiderMultusConfig{
				Spec: spiderpoolv2beta1.MultusCNIConfigSpec{
					CniType:           ptr.To(constant.MacvlanCNI),
					CoordinatorConfig: coordinatorSpec,
				},
			}
			mutateSpiderMultusConfig(logutils.IntoContext(context.Background(), zap.NewNop()), smc)

			raw, err := json.Marshal(generateCoordinatorCNIConf(smc.Spec.CoordinatorConfig))
			Expect(err).NotTo(HaveOccurred())

			var decoded map[string]interface{}
			Expect(json.Unmarshal(raw, &decoded)).To(Succeed())
			Expect(decoded).To(expected)
		},
		Entry("set without podCIDRType", &spiderpoolv2beta1.CoordinatorSpec{PodRPFilter: ptr.To(2)},
			HaveKeyWithValue("podRPFilter", float64(2))),
		Entry("set to 0", &spiderpoolv2beta1.CoordinatorSpec{PodRPFilter: ptr.To(0)},
			HaveKeyWithValue("podRPFilter", float64(0))),
		Entry("unset", &spiderpoolv2beta1.CoordinatorSpec{}, Not(HaveKey("podRPFilter"))),
		Entry("unset with podCIDRType", &spiderpoolv2beta1.CoordinatorSpec{PodCIDRType: ptr.To("auto")},
			Not(HaveKey("podRPFilter"))),
		Entry("no coordinator section", nil, Not(HaveKey("podRPFilter"))),
	)
})
