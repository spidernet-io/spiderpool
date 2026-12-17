// Copyright 2026 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package gcmanager

import (
	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"

	electionmock "github.com/spidernet-io/spiderpool/pkg/election/mock"
)

var _ = Describe("Pod informer", Label("pod_informer_test"), func() {
	var gc *SpiderGC

	BeforeEach(func() {
		originalLogger := logger
		DeferCleanup(func() { logger = originalLogger })
		logger = zap.NewNop()

		mockCtrl := gomock.NewController(GinkgoT())
		elector := electionmock.NewMockSpiderLeaseElector(mockCtrl)
		elector.EXPECT().IsElected().Return(true).AnyTimes()

		gc = &SpiderGC{
			PodDB:    NewPodDBer(10),
			gcConfig: &GarbageCollectionConfig{},
			leader:   elector,
		}
	})

	It("traces a deleted Pod that arrives as a tombstone", func() {
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "pod1",
				Namespace: "ns1",
				UID:       "uid1",
			},
		}
		gc.onPodDel(cache.DeletedFinalStateUnknown{Key: "ns1/pod1", Obj: pod})

		entries := gc.PodDB.ListAllPodEntries()
		Expect(entries).To(HaveLen(1))
		Expect(entries[0].PodName).To(Equal("pod1"))
		Expect(entries[0].UID).To(Equal("uid1"))
	})

	It("ignores a tombstone that does not hold a Pod", func() {
		gc.onPodDel(cache.DeletedFinalStateUnknown{Key: "ns1/cm1", Obj: &corev1.ConfigMap{}})

		Expect(gc.PodDB.ListAllPodEntries()).To(BeEmpty())
	})
})
