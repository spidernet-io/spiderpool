// Copyright 2026 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package subnetmanager

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"

	"github.com/spidernet-io/spiderpool/pkg/constant"
	spiderpoolv2beta1 "github.com/spidernet-io/spiderpool/pkg/k8s/apis/spiderpool.spidernet.io/v2beta1"
)

var _ = Describe("Subnet informer handlers", Label("subnet_informer_internal_test"), func() {
	var sc *SubnetController

	BeforeEach(func() {
		originalLogger := InformerLogger
		DeferCleanup(func() { InformerLogger = originalLogger })
		InformerLogger = zap.NewNop()

		sc = &SubnetController{
			Workqueue:          workqueue.NewRateLimitingQueue(workqueue.DefaultControllerRateLimiter()),
			MaxWorkqueueLength: 10,
		}
		DeferCleanup(sc.Workqueue.ShutDown)
	})

	It("enqueues the owner Subnet of an IPPool delete that arrives as a tombstone", func() {
		pool := &spiderpoolv2beta1.SpiderIPPool{
			ObjectMeta: metav1.ObjectMeta{
				Name: "pool1",
				Labels: map[string]string{
					constant.LabelIPPoolOwnerSpiderSubnet: "subnet1",
				},
			},
		}
		sc.enqueueSubnetOnIPPoolChange(cache.DeletedFinalStateUnknown{Key: "pool1", Obj: pool})

		Expect(sc.Workqueue.Len()).To(Equal(1))
		key, _ := sc.Workqueue.Get()
		Expect(key).To(Equal("subnet1"))
	})

	It("ignores a tombstone that does not hold an IPPool", func() {
		sc.enqueueSubnetOnIPPoolChange(cache.DeletedFinalStateUnknown{Key: "pool1", Obj: &spiderpoolv2beta1.SpiderSubnet{}})

		Expect(sc.Workqueue.Len()).To(Equal(0))
	})
})
