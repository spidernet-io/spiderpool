// Copyright 2026 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package coordinatormanager

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	networkingv1alpha1 "k8s.io/api/networking/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"

	"github.com/spidernet-io/spiderpool/pkg/lock"
)

var _ = Describe("Coordinator informer", Label("coordinator_informer_test"), func() {
	var cc *CoordinatorController

	BeforeEach(func() {
		originalLogger := InformerLogger
		DeferCleanup(func() { InformerLogger = originalLogger })
		InformerLogger = zap.NewNop()
		cc = &CoordinatorController{
			Workqueue: workqueue.NewRateLimitingQueue(workqueue.DefaultControllerRateLimiter()),
		}
		DeferCleanup(cc.Workqueue.ShutDown)
	})

	It("enqueues a ConfigMap delete that arrives as a tombstone", func() {
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      kubeadmConfigMap,
				Namespace: metav1.NamespaceSystem,
			},
		}
		cc.enqueueCoordinatorOnConfigMapDeleted(cache.DeletedFinalStateUnknown{Key: "kube-system/" + kubeadmConfigMap, Obj: cm})

		Expect(cc.Workqueue.Len()).To(Equal(1))
		key, _ := cc.Workqueue.Get()
		Expect(key).To(Equal("ConfigMap/" + kubeadmConfigMap))
	})

	It("ignores a tombstone that does not hold a ConfigMap", func() {
		cc.enqueueCoordinatorOnConfigMapDeleted(cache.DeletedFinalStateUnknown{Key: "kube-system/" + kubeadmConfigMap, Obj: &corev1.Pod{}})

		Expect(cc.Workqueue.Len()).To(Equal(0))
	})

	It("enqueues a ServiceCIDR that is gone after a relist", func() {
		serviceCIDR := &networkingv1alpha1.ServiceCIDR{
			ObjectMeta: metav1.ObjectMeta{
				Name:            "kubernetes",
				ResourceVersion: "1",
			},
		}

		var listLock lock.Mutex
		listed := []networkingv1alpha1.ServiceCIDR{*serviceCIDR}
		watchBroken := false
		watchers := make(chan *watch.FakeWatcher, 1)
		lw := &cache.ListWatch{
			ListFunc: func(metav1.ListOptions) (runtime.Object, error) {
				listLock.Lock()
				defer listLock.Unlock()
				return &networkingv1alpha1.ServiceCIDRList{
					ListMeta: metav1.ListMeta{ResourceVersion: "2"},
					Items:    listed,
				}, nil
			},
			WatchFunc: func(metav1.ListOptions) (watch.Interface, error) {
				listLock.Lock()
				defer listLock.Unlock()
				if watchBroken {
					return nil, errors.New("watch failed")
				}
				w := watch.NewFake()
				watchers <- w
				return w, nil
			},
		}
		informer := cache.NewSharedIndexInformer(lw, &networkingv1alpha1.ServiceCIDR{}, 0, cache.Indexers{})
		Expect(cc.addServiceCIDRHandler(informer)).To(Succeed())

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)
		go informer.Run(ctx.Done())
		Expect(cache.WaitForCacheSync(ctx.Done(), informer.HasSynced)).To(BeTrue())
		Eventually(cc.Workqueue.Len).Should(Equal(1))
		key, _ := cc.Workqueue.Get()
		cc.Workqueue.Done(key)

		// The delete happens while no watch is open, so the relist reports it
		// as a DeletedFinalStateUnknown.
		listLock.Lock()
		listed = nil
		watchBroken = true
		listLock.Unlock()
		(<-watchers).Stop()

		Eventually(cc.Workqueue.Len, 30*time.Second).Should(Equal(1))
		key, _ = cc.Workqueue.Get()
		Expect(key).To(Equal("ServiceCIDR/kubernetes"))
	})
})
