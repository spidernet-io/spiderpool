// Copyright 2026 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0

package gcmanager

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestGCManager(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "GCManager Suite", Label("gcmanager", "unittest"))
}
