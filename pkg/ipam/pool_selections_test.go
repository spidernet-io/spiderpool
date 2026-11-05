// Copyright 2026 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	"github.com/spidernet-io/spiderpool/api/v1/agent/models"
	"github.com/spidernet-io/spiderpool/pkg/constant"
	"github.com/spidernet-io/spiderpool/pkg/ippoolmanager"
	"github.com/spidernet-io/spiderpool/pkg/types"
)

// fakePoolSelectionManager embeds IPPoolManager so only ParseWildcardPoolNameList,
// which is reached before the candidate precheck, needs to be implemented.
type fakePoolSelectionManager struct {
	ippoolmanager.IPPoolManager
	emptyWildcard bool
}

func (f *fakePoolSelectionManager) ParseWildcardPoolNameList(_ context.Context, poolNames []string, _ types.IPVersion) ([]string, bool, error) {
	if f.emptyWildcard {
		return nil, true, nil
	}
	return poolNames, false, nil
}

var _ = Describe("Empty IPPool candidates after family filtering", Label("ipam_allocate_test"), func() {
	// Issue #5849: a pool selection can resolve to nothing, for example a
	// wildcard that matches no IPPool, and the allocation used to continue with
	// an empty candidate list, which reaches the CNI as an empty "ips" field.
	newPod := func(anno string) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "pod",
				Namespace:   "default",
				Annotations: map[string]string{constant.AnnoPodIPPool: anno},
			},
		}
	}
	addArgs := &models.IpamAddArgs{IfName: ptr.To("eth0")}

	It("stops the allocation when the disabled IP family leaves no candidate", func() {
		inst := &ipam{
			config:        IPAMConfig{EnableIPv4: true, EnableIPv6: false},
			ipPoolManager: &fakePoolSelectionManager{},
		}
		_, err := inst.genToBeAllocatedSet(context.TODO(), addArgs, newPod(`{"ipv6":["v6-pool"]}`), types.PodTopController{})
		Expect(err).To(HaveOccurred())
		Expect(errors.Is(err, constant.ErrNoAvailablePool)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring("no IPPool candidate left for NIC eth0"))
	})

	It("stops the allocation when a wildcard matches no IPPool", func() {
		inst := &ipam{
			config:        IPAMConfig{EnableIPv4: true},
			ipPoolManager: &fakePoolSelectionManager{emptyWildcard: true},
		}
		_, err := inst.genToBeAllocatedSet(context.TODO(), addArgs, newPod(`{"ipv4":["zero-*"]}`), types.PodTopController{})
		Expect(err).To(HaveOccurred())
		Expect(errors.Is(err, constant.ErrNoAvailablePool)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring("no IPPool candidate left for NIC eth0"))
	})
})
