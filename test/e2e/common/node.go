// Copyright 2022 Authors of spidernet-io
// SPDX-License-Identifier: Apache-2.0
package common

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/hashicorp/go-multierror"
	. "github.com/onsi/ginkgo/v2"
	e2e "github.com/spidernet-io/e2eframework/framework"
	corev1 "k8s.io/api/core/v1"
)

// Restart the node and wait for the cluster to be ready and the Pods in the cluster to "running".
// In a "Kind" cluster, it is not recommended to set `nodes` to `nil`.
// Restarting all nodes will cause the spiderpool component to fail to pull up, further rendering the cluster unavailable.
func RestartNodeUntilClusterReady(ctx context.Context, frame *e2e.Framework, nodes ...string) error {
	var err error
	var nodeList *corev1.NodeList

	nodeList, err = frame.GetNodeList()
	if err != nil {
		return err
	}
	if nodes == nil {
		for _, nodeObj := range nodeList.Items {
			nodes = append(nodes, nodeObj.Name)
		}
	}

	for _, v := range nodes {
		arg := fmt.Sprintf("docker restart %s", v)
		cmd := exec.Command("/bin/bash", "-c", arg)
		_, err := ExecCommand(ctx, cmd)
		if err != nil {
			return errors.New("failed to execute command")
		}
		GinkgoWriter.Printf("Successful execution of the command %v \n", arg)
	}

	// Waiting for nodes to be ready
	_, err = frame.WaitClusterNodeReady(ctx)
	if err != nil {
		GinkgoWriter.Printf("Nodes %v not ready in the expected time \n", nodes)
		return err
	}
	GinkgoWriter.Println("All nodes in the cluster are ready")

	err = frame.WaitAllPodUntilRunning(ctx)
	if err != nil {
		return err
	}
	GinkgoWriter.Println("Check that the status of all Pods in the cluster is running")
	return nil
}

// WaitNoStalePodSandbox waits until every ready Pod sandbox on the given kind nodes
// belongs to a Pod that still exists in the API server.
// A sandbox whose Pod has already been deleted still holds its network (and IPs)
// until the kubelet tears it down through CNI DEL. If the CNI becomes unavailable
// at that moment (e.g. spiderpool-agent restarts and removes the multus config),
// the teardown fails and the leftover interface conflicts with the IP that has
// already been reclaimed and reassigned to a new Pod.
func WaitNoStalePodSandbox(ctx context.Context, frame *e2e.Framework, nodes []string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var lastErr error
	for {
		lastErr = checkNoStalePodSandbox(ctx, frame, nodes)
		if lastErr == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for stale Pod sandboxes to be torn down: %w", lastErr)
		case <-time.After(5 * time.Second):
		}
	}
}

func checkNoStalePodSandbox(ctx context.Context, frame *e2e.Framework, nodes []string) error {
	podList, err := frame.GetPodList()
	if err != nil {
		return fmt.Errorf("failed to list Pods: %w", err)
	}
	existingUIDs := make(map[string]struct{}, len(podList.Items))
	for _, pod := range podList.Items {
		existingUIDs[string(pod.UID)] = struct{}{}
		// The sandbox of a static Pod uses the static Pod UID, which is recorded
		// in the mirror Pod annotation rather than in the mirror Pod UID.
		if hash, ok := pod.Annotations[corev1.MirrorPodAnnotationKey]; ok {
			existingUIDs[hash] = struct{}{}
		}
	}

	var stale []string
	for _, node := range nodes {
		out, err := frame.DockerExecCommand(ctx, node, "crictl pods --state ready -o json 2>/dev/null")
		if err != nil {
			return fmt.Errorf("failed to list Pod sandboxes on node %s: %w, output: %s", node, err, out)
		}
		var sandboxes struct {
			Items []struct {
				ID       string `json:"id"`
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
					UID       string `json:"uid"`
				} `json:"metadata"`
			} `json:"items"`
		}
		if err := json.Unmarshal(out, &sandboxes); err != nil {
			return fmt.Errorf("failed to parse Pod sandboxes on node %s: %w, output: %s", node, err, out)
		}
		for _, sb := range sandboxes.Items {
			if _, ok := existingUIDs[sb.Metadata.UID]; !ok {
				stale = append(stale, fmt.Sprintf("%s/%s/%s(sandbox %.12s)", node, sb.Metadata.Namespace, sb.Metadata.Name, sb.ID))
			}
		}
	}

	if len(stale) != 0 {
		return fmt.Errorf("found ready sandboxes of deleted Pods: %s", strings.Join(stale, ", "))
	}
	return nil
}

func GetNodeNetworkInfo(ctx context.Context, frame *e2e.Framework, nodeList []string) error {
	var jobResult *multierror.Error
	for _, node := range nodeList {
		GinkgoWriter.Printf("=============== Check the network information of the node %v ============== \n", node)
		commands := []string{
			"ip a || true",
			"ip link show || true",
			"ip n || true",
			"ip -6 n || true",
			"ip rule || true",
			"ip -6 rule || true",
			"ip route || true",
			"ip route show table 100 || true",
			"ip route show table 101 || true",
			"ip route show table 500 || true",
			"ip -6 route || true",
			"ip -6 route show table 100 || true",
			"ip -6 route show table 101 || true",
			"ip -6 route show table 500 || true",
		}

		for _, command := range commands {
			GinkgoWriter.Printf("--------------- execute %v in node: %v ------------ \n", command, node)
			out, err := frame.DockerExecCommand(ctx, node, command)
			if err != nil {
				jobResult = multierror.Append(jobResult, fmt.Errorf("node %v: command '%v' failed with error: %w, output: %s", node, command, err, out))
			}
		}
	}

	return jobResult.ErrorOrNil()
}
