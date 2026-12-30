# Calico + Macvlan Multi-CNI Data Forwarding Process

**English** | [**简体中文**](./multi_cni_coexist-zh_CN.md)

## Background

CNIs are important components of a Kubernetes cluster. Typically, one CNI (e.g. Calico) is deployed and is responsible for the connectivity of the cluster network. In some cases, customers may use multiple types of CNIs in the cluster based on performance, security, etc., such as Macvlan CNIs of the Underlay type, and then there may be multiple Pods of different CNI types in a cluster, and different types of Pods are suitable for different scenarios:

* Pod with a single Calico NIC: System components such as CoreDNS do not have the need for a fixed IP, nor do they need to communicate with north-south traffic, but only need to communicate with east-west traffic in the cluster.
* Pods with a single Macvlan card: For applications with special requirements for performance and security, or for traditional up-cloud applications that require direct north-south traffic with the Pod IP.
* Multi-Card Pod with Calico and Macvlan cards: A combination of both. Both need to access cluster north-south traffic with a fixed Pod IP and cluster east-west traffic (e.g., with a Calico Pod or Service).

In addition, when multiple CNI pods exist in a cluster, there are actually two different data forwarding schemes in the cluster: Underlay and Overlay. this can lead to a number of other issues:

* Pods using the Underlay network cannot access the cluster's north-south traffic.
* Pods using Underlay networks cannot communicate directly with Pods using Overlay networks in the cluster: Due to inconsistent forwarding paths, Overlay networks often need to go through nodes for secondary forwarding, whereas Underlay networks are generally forwarded directly through the underlying gateway. Therefore, when they access each other, packet loss may occur because the underlying switch does not synchronize the routes of the cluster subnet.
* Using two network modes for a cluster may increase the complexity of use and operation, such as IP address management.

Spiderpool is a complete Underlay network solution that solves the interoperability problem when there are multiple CNIs in a cluster and reduces the IP address operation and maintenance burden. The following section describes the data forwarding process between them.

## Quick start

* Calico + Macvlan multi-network card quickstart can be found in [get-stared-calico](../usage/install/overlay/get-started-calico.md)
* For a single Macvlan card see [get-started-macvlan](../usage/install/underlay/get-started-macvlan.md).
* Underlay CNI Access Service See [underlay_cni_service](../usage/underlay_cni_service.md)
* On multi-NIC nodes with standalone (non-bonded) NICs, see [Source IP and Next-Hop Selection on Multi-NIC Hosts](./multi_cni_coexist.md#source-ip-on-multi-nic-hosts) for hijack gateways, route source hints, and SNAT behavior.

## Serval Data forwarding Flow

Below are several typical communication scenarios:

* [Macvlan Accessing Macvlan Pods](#data-forwarding-process-between-macvlan-pods)

* [Macvlan Pod Access to Macvlan Pod's Service](#macvlan-pod-access-to-macvlan-pods-service)

* [Macvlan Accessing Calico Pods](#macvlan-access-to-calico-pod)

* [Macvlan Pod Accessing Calico Pod's Service](#macvlan-pod-accessing-calico-pods-service)
* [Calico+Macvlan Multi-NIC Pods Accessing Calico and Macvlan Pods](#calicomacvlan-multi-nic-pod-accessing-calico-and-macvlan-pods)
* [Calico+Macvlan Multi-NIC Pods Accessing Service](#calicomacvlan-multi-nic-pod-accessing-service)
* [Accessing NodePort of Calico-Macvlan Multi-NIC Pods](#accessing-nodeport-of-calico-macvlan-multi-nic-pod-as-shown-by-the-black-arrow-in-figure-5)


### Data Forwarding Process Between Macvlan Pods

![Macvlan Pod Communication Flow](../images/macvlan-macvlan.png)

#### Macvlan Access to Pods in the Same Subnet

As shown in `Figure 1` `Label 2`, Macvlan Pod1(172.16.1.3) directly accesses Macvlan Pod2(172.16.1.2) through the Macvlan Bridge mode mechanism. Whether on the same node or different nodes, gateway forwarding is not required.

#### Macvlan Access to Pods in Different Subnets

As shown in `Figure 1` `Label 1`, Macvlan Pod1(172.16.1.2) accesses cross-segment and cross-node Macvlan Pod2(172.16.2.100) or cross-segment but same-node Macvlan Pod3(172.17.1.100). Due to different network segments, gateway forwarding is required.

#### Macvlan Pod Access to Local Node

As shown in `Figure 1` `Label 3`: Due to the Macvlan bridge mechanism, Macvlan sub-interfaces cannot communicate directly with the Master interface. Therefore, we created a veth network card in the Macvlan Pod (e.g., 172.17.1.100) and set up routes in both Pod and node to solve the communication issue. The node(172.17.1.1) accesses Macvlan Pod(172.17.1.100) according to the route in node table500, forwarding from vethxxx to the Pod's network namespace.

        # pod network namespace
        ~# ip r 
        172.17.1.1 dev veth0 
        # host network namespace
        ~# ip r show table 500
        172.17.1.100 dev vethxxx

### Macvlan Pod Access to Macvlan Pod's Service

![Macvlan Pod Access to Macvlan Pod's Service](../images/macvlan-macvlan-service.png)

*Accessing ClusterIP (as shown by the black line in `Figure 2`)*:

* Macvlan Pod(172.17.1.100) accessing ClusterIP(10.233.0.100) matches Pod internal routing and forwards packets through veth0 network card to the node

        # pod network namespace
        ~# ip r 
        10.233.0.0/18 dev veth0 

* Through the Service DNAT rules set by node Kube-proxy, ClusterIP(10.233.0.100) is resolved to target Macvlan Pod(172.17.1.200), and packets are forwarded to 172.17.1.200 through inter-node network. At this point, the source address has been SNAT'd to node IP: 172.17.1.1.
* Upon reaching Node2(172.17.1.2), packets are forwarded to target Pod(172.17.1.200) through vethxx via the host's table500 routing table.
* When the target Pod(172.17.1.200) sends response packets, its destination address is Node1's address: 172.17.1.1, so response packets are sent from veth0 through the node network back to Node1. Through Node1's Kube-proxy iptables rules, the source address is restored to ClusterIP(10.233.0.100) and destination address to Macvlan Pod(172.17.1.100)
* Through the host's table500 routing table, response packets are forwarded via vethxx network card to source Pod(172.17.1.100), completing the access process.

Accessing NodePort Service:

as shown by the red line in `Figure 2`:

> Focus on the scenario where NodePort Service is configured with ExternalTrafficPolicy=Local.

* An external client: 1.1.1.1 accesses NodePort: 172.17.1.1:32456. Packets first reach node Node1(172.17.1.1) through external routing
* Through the host's Kube-proxy configured iptables DNAT rules, the destination address is rewritten to Macvlan Pod(172.17.1.100), and through the host's table500 routing table, packets are forwarded via vethxx to the target Pod.
* When the Pod sends response packets, seeing destination address 1.1.1.1, it matches the Pod's default route and forwards from eth0, causing communication failure. Spiderpool solves this by setting the following iptables rules and policy routing in the Pod's network namespace, ensuring NodePort traffic received by veth0 is still forwarded to the node via veth0.

        # pod network namespace
        iptables -i veth0 --set-xmark 0x1 ...
        ~# ip rule 
        from all fwmark 0x1 lookup 100
        ~# ip r show table 100
        default dev veth0

* Through the node's network protocol stack, the packet's source address is changed to the node's IP(172.17.1.1), then through external cluster routing, packets are sent to the client(1.1.1.1), completing the access process.

### Macvlan Access to Calico Pod

![macvlan-calico-pod](../images/macvlan-calico.png)

There are three main scenarios:

Macvlan Pod accessing Calico Pod on the same node (as shown in `Figure 3 Path 1`):

* Macvlan Pod(172.16.100.2) accessing Calico Pod(10.233.100.3/18), packets match Pod routing(`10.233.64.0/18 via veth0`), forwarding packets from veth0 network card to the node.
* Packets match on the node: Calico's virtual route(`10.233.100.3 dev calixxx`) forwards packets through Calico virtual network card to Calico Pod(10.233.100.3).
* Response packets are sent to the node through Calico virtual network card(calixxx), and since the destination address is Macvlan Pod(172.16.100.2), matching route(`172.16.100.2 dev vethxxx table 500`) forwards to Macvlan Pod, completing the access.

Macvlan Pod accessing Calico Pod across nodes (nodes in same subnet, as shown in Figure 3: 2->2.1):

* Macvlan Pod(172.16.100.2) accessing Calico Pod(10.233.200.2/18), packets match Pod routing(`10.233.64.0/18 via veth0`), forwarding packets from veth0 network card to the node.
* Through inter-node Calico routing, packets are forwarded to peer node(172.16.1.3). Since the destination address is 10.233.200.2, matching node's Calico route(`10.233.100.2 dev calixxx`) forwards packets through Calico virtual network card to Calico Pod(10.233.100.2).
* Since the original source address is Macvlan Pod(172.16.100.2), Calico Pod will forward response packets first to its local node(172.16.1.3), then directly forward response packets to Macvlan Pod(172.16.100.2) without going through node forwarding, causing inconsistent packet forwarding paths. This may cause the kernel to mark the packet's conntrack state as invalid, leading to packet drop by a kube-proxy iptables rule:

          ~# iptables-save  -t filter | grep '--ctstate INVALID -j DROP'
          iptables -A FORWARD -m conntrack --ctstate INVALID -j DROP

This rule was originally implemented to solve the issue raised in [#Issue 74839](https://github.com/kubernetes/kubernetes/issues/74839), where some TCP packets exceeding window limits were marked as invalid conntrack state by the kernel, causing the entire TCP connection to reset. The k8s community addressed this by implementing this rule, but it may affect scenarios with inconsistent packet paths. Related community issues include: [#Issue 117924](https://github.com/kubernetes/kubernetes/issues/117924), [#Issue 94861](https://github.com/kubernetes/kubernetes/issues/94861), [#Issue 177](https://github.com/spidernet-io/cni-plugins/issues/177).

We helped resolve this issue through community collaboration, ultimately fixed in [only drop invalid cstate packets if non liberal](https://github.com/kubernetes/kubernetes/pull/120412) for kubernetes version v1.29. We need to ensure each node's sysctl parameter is set: `sysctl -w net.netfilter.nf_conntrack_tcp_be_liberal=1`, and restart Kube-proxy. This prevents kube-proxy from implementing the drop rule, avoiding impact on communication between single Macvlan pod and single Calico pod.

After execution, check if the drop rule still exists on the node. No output indicates normal operation. Otherwise, check if sysctl is correctly set and if kube-proxy has been restarted.

        ~# iptables-save -t filter | grep '--ctstate INVALID -j DROP'

> Note: Must ensure k8s version is greater than v1.29. If your k8s version is below v1.29, this issue cannot be avoided.

#### Macvlan Pod Access to the Calico IP of a Calico+Macvlan Multi-NIC Pod

When a single Macvlan Pod accesses the Calico IP of a Calico+Macvlan multi-NIC Pod, the result depends on the return path selected inside the multi-NIC Pod.

For example, assume the Macvlan Pod is `172.100.0.201`, and the multi-NIC Pod has:

* Calico interface `eth0`: `10.233.106.188`
* Macvlan interface `net1`: `172.100.0.202/16`
* Main routing table keeps the direct Macvlan subnet route: `172.100.0.0/16 dev net1`

The request packet reaches the multi-NIC Pod through the Calico path:

    172.100.0.201 -> 10.233.106.188

However, the response packet matches the direct route in the Pod main table and is sent from `net1`:

    10.233.106.188 -> 172.100.0.201 dev net1

The Macvlan Pod can receive the SYN-ACK and continue sending ACK and HTTP data. The packet loss happens later on the node that hosts the multi-NIC Pod: the ACK/HTTP packets return through the Calico tunnel and are dropped by Calico's workload ingress chain before they are delivered to the Pod. The connection on that node may stay in `SYN_SENT [UNREPLIED]`, and the packet may match a rule similar to:

    cali-tw-<workload> -m conntrack --ctstate INVALID -j DROP

This is different from the kube-proxy `KUBE-FORWARD` INVALID drop issue described above. Setting `net.netfilter.nf_conntrack_tcp_be_liberal=1` and restarting kube-proxy removes the kube-proxy rule, but it does not remove Calico's workload endpoint INVALID check.

There are several ways to avoid this case:

* Prefer accessing the multi-NIC Pod by its Macvlan IP when the client is in the same Macvlan subnet.
* Prefer accessing the multi-NIC Pod through Service. ClusterIP access is handled through kube-proxy and was verified to work in this topology.
* If this asymmetric direct Pod-IP path must be supported, set Calico Felix configuration `disableConntrackInvalidCheck: true`. This removes the Calico workload endpoint `ctstate INVALID` drop rule, but it is a cluster-level Calico behavior change and should be evaluated carefully before enabling it in production.

Example:

    apiVersion: crd.projectcalico.org/v1
    kind: FelixConfiguration
    metadata:
      name: default
    spec:
      disableConntrackInvalidCheck: true

### Macvlan Pod Accessing Calico Pod's Service

![macvlan-calico-service](../images/macvlan-calico-service.png)

* Macvlan Pod(172.16.100.2) inserts a route to intercept service traffic, making Pod access to ClusterIP(10.233.0.100) forward packets through veth0 network card to node Node1(172.16.1.2).

        ～# ip r
        10.233.0.0/18 via 10.7.168.71 dev veth0 src 172.16.100.2

* After packets are forwarded to node Node1(172.16.1.2), the host network stack's kube-proxy converts clusterip to Calico Pod's IP: 10.233.200.2. Then through Calico's tunnel routing forwards to node Node2(172.16.1.3). Note that when request packets are sent from node3, their source address is SNAT'd to Node1's IP(172.16.1.2). This ensures response packets can return via the same path, avoiding inconsistent routing paths when Macvlan Pod accesses Calico Pod. After request packets are forwarded to host Node2, they are forwarded to Calico Pod(10.233.200.2) through the node's calixxx virtual network card.

* Calico Pod(10.233.200.2) forwards response packets to node Node2. At this point, the response packet's destination address is node Node1(172.16.1.2), so it's forwarded to Node1 through node routing. Then through Kube-proxy, the destination address is rewritten to Macvlan Pod's IP: 172.16.100.2, and source address to ClusterIP(10.233.0.100). Then matching the host's route table500(`172.16.100.2 dev vethxxx table 500`), packets are sent to Macvlan Pod, completing the access.

### Calico+Macvlan Multi-NIC Pod Accessing Calico and Macvlan Pods

![calico-macvlan-pod](../images/macvlan-overlay.png)

As shown in `Figure 4`: Node1 runs a Calico-Macvlan Pod (with both calico and macvlan network cards), while Node2 runs a Macvlan Pod (with only macvlan network card) and a Calico Pod (with only calico network card).

Calico + Macvlan Multi-NIC Pod Accessing Calico Pod:

as shown by red line in Figure 4:

* Calico-Macvlan Pod has two network cards, Spiderpool coordinates routing between multiple cards, enabling Pod to access both Overlay and Underlay networks.

        ~# # all routing-table of eth0(calico)
        ~# ip route show table main
        172.16.1.2 dev eth0
        10.233.64.0/18 dev eth0
        172.16.0.0/16 dev net1
        default via 169.254.1.1 dev eth0
        ~# # all routing-table of net1(macvlan)
        ~# ip route show table 101
        default via 172.16.0.1 dev net1
        172.16.0.0/16 dev net1

* When Calico-Macvlan Pod accesses Calico Pod(10.233.100.4), it matches Pod routing(`10.233.64.0/18 dev eth0`) and sends packets through eth0 to node Node1(172.16.1.1), with source address being Calico network card's IP(10.233.100.3). Since the destination address is 10.233.100.4, packets are forwarded through inter-node Calico network to node Node2(172.16.1.2), and finally to Calico Pod.
* When Calico Pod sends response packets, the destination address is Calico-Macvlan Pod's calico network card IP(10.233.100.3). This process is similar to communication between Calico Pods, forwarding response packets through Calico node routing to Node1, then through Calico's virtual routing to Calico-Macvlan Pod, completing the access.

Calico + Macvlan Multi-NIC Pod Accessing Macvlan Pod

as shown by black line in Figure 4:

* Calico-Macvlan Pod has two network cards, Spiderpool coordinates routing between multiple cards, enabling Pod to access both Overlay and Underlay networks simultaneously.

        ~# # all routing-table of eth0(calico)
        ~# ip route show table main
        172.16.1.2 dev eth0
        10.233.64.0/18 dev eth0
        default via 169.254.1.1 dev eth0
        172.16.0.0/16 dev net1
        ～# ip route show table 101
        ~# # all routing-table of net1(macvlan)
        ~# ip route show table 101
        default via 172.16.0.1 dev net1
        172.16.0.0/16 dev net1

* When Calico-Macvlan Pod accesses Macvlan Pod(172.16.100.3), packets match routing(`172.16.0.0/16 dev net1`) and are sent through Pod's macvlan network card `net1`.
* Packets are forwarded directly through Underlay network to Node2's Macvlan Pod(172.16.100.3)
* When Macvlan Pod(172.16.100.3) sends response packets, since the destination address is 172.16.100.2, packets are sent back to Calico-Macvlan Pod through Underlay network, completing the access.

### Calico+Macvlan Multi-NIC Pod Accessing Service

![calico-macvlan-service](../images/calico-macvlan-nodeport.png)

Node1 runs a Macvlan Pod (with only one Macvlan network card: 172.16.100.3) and a Calico Pod (with only one Calico network card: 10.233.100.4).

Calico-Macvlan Multi-NIC Pod Accessing ClusterIP (endpoint using Calico network)

As shown by the blue arrow in `Figure 5`:

* According to the routing in the Pod, traffic accessing ClusterIP is forwarded through eth0 to node Node2. Then, the kube-proxy on the node resolves the target clusterip address to the Calico Pod's IP: 10.233.100.4, and forwards it through the node's routing to the target host Node1, finally forwarding it to the Calico Pod through the calixxx virtual network card.
* Response packets are forwarded through eth0 to node Node1, with the destination address being the Calico-Macvlan Pod's Calico network card IP: 10.233.100.3. They are then forwarded through inter-node Calico routing to Node2. Subsequently, Node2's kube-proxy rewrites the source address to the clusterip address, and then sends it to the Calico-Macvlan Pod through the calixxx virtual network card, completing the access.

Calico-Macvlan Multi-NIC Pod Accessing ClusterIP (endpoint using Macvlan network)

As shown by the red arrow in `Figure 5`:

* According to the routing in the Pod, traffic accessing ClusterIP is forwarded through eth0 to node Node2. Then, the kube-proxy on the node resolves the target clusterip address to the Macvlan Pod's IP: 172.16.100.3, and forwards it through inter-node routing to the target host Node1. Note that when packets are sent from Node2, their source address has already been SNAT'd to: 172.16.1.3.
* Upon reaching Node1, packets are forwarded through the vethxxx virtual network card, ultimately reaching the Macvlan Pod.
* When response packets are sent, since the destination address is Node2's IP, the packets are directly forwarded through eth0 to Node2. After passing through Node2's kube-proxy, the source address is rewritten to the clusterip address, and the destination address is changed to the Calico-Macvlan Pod's Calico IP (10.233.100.3). Finally, the packets are sent to the Calico-Macvlan Pod through the calixxx virtual network card, completing the access.

### Accessing NodePort of Calico-Macvlan Multi-NIC Pod (as shown by the black arrow in `Figure 5`)

* An external client (172.16.1.100) accesses NodePort Service (172.16.1.3:32567). The packets are routed externally to Node2 (172.16.1.3), and through the iptables DNAT rules set by Kube-proxy, the destination address is changed to: 10.233.100.3 (the Calico network card IP of the Pod), and then forwarded to the Pod through the calixxx virtual network card.
* When the Pod sends response packets, the destination address is: 172.16.1.100. The response packets are sent directly through net1 (the IP of the Pod's Macvlan network card) to 172.16.1.100. The client receives the packets and finds that the five-tuple does not match, so it discards the packets.
* To resolve this issue caused by asymmetric routing, Spiderpool tunes the policy routing in the Pod to ensure that the response packets to NodePort are sent out from eth0.

        ~# ip rule
        ...
        from 10.233.100.3 lookup 100
        ~# ip route show table 100
        default via 169.254.1.1 dev eth0

* After tuning the policy routing, response packets are sent from eth0 to Node2, and through Kube-proxy, the source address is changed to Node2's IP (172.16.1.3), with the destination address being: 172.16.1.100. The response packets are routed externally to 172.16.1.100, completing the access.

> Note: The issue of asymmetric routing when accessing NodePort only exists when the default route of the multi-NIC Pod is on eth0. If the default route is on net1, this issue does not occur.

## Source IP and Next-Hop Selection on Multi-NIC Hosts { #source-ip-on-multi-nic-hosts }

On a multi-NIC node (for example, a bonded interface `bond0` with IP `10.0.129.8` and a standalone non-bonded NIC with IP `192.168.0.134`), you may observe:

    $ ip r get 172.95.72.208
    172.95.72.208 dev cali2a18f34ffb4 src 192.168.0.134 uid 1000

    $ ip r get 172.96.86.96
    172.96.86.96 via 10.0.129.254 dev bond0 src 10.0.129.8

It is easy to interpret `src 192.168.0.134` as "Coordinator forces Pod traffic to SNAT to the non-bonded NIC IP". In reality, three different IP roles must be distinguished, and coordinator does not perform SNAT.

### Distinguish gateway, route `src`, and packet source

* **`via` (next-hop gateway IP)** in a Pod route: determines only how the Pod resolves the L2 next-hop neighbor for that route. It is not written into the packet header.
* **`src` on a route**: the preferred source address used by the kernel when the sender has not already specified a source IP. Route `src` does not rewrite the source IP of packets that are already forwarded through the host with a source IP.
* **Actual packet source on the wire**: the source IP seen by the destination. For Pod traffic, it is the Pod's source IP unless kube-proxy or Calico NAT (SNAT/MASQUERADE) on the host rewrites it. Coordinator itself installs **no SNAT or MASQUERADE rules**; its only iptables rules are mangle `MARK`/`CONNMARK` rules inside the Pod network namespace in underlay mode to steer replies back through `veth0`.

Also note the network namespace in which `ip r get` runs:

* `cali2a18f34ffb4` is Calico's host-side workload interface, which exists only in the **host network namespace**. Running `ip r get <IP>` on the node inspects host routing, not the routes inside a Pod.
* `ip route get <dst>` performs a live lookup and prints the source address the kernel would select for host-originated traffic. It prints `src ...` even when the installed route has no `src` attribute. To inspect the installed route entry itself, use `ip route show table main` (or `ip route get <dst> fibmatch` on iproute2 versions that support `fibmatch`).
* A host route `172.95.72.208 dev cali...` reaches a local Calico workload over a virtual veth pair. Calico's `cali...` interface normally has no IPv4 address assigned. When the route has no `src` hint, the kernel's `inet_select_addr()` falls back to selecting an IPv4 address from other non-loopback host interfaces in device registration order. As a result, host `ip r get` (and MASQUERADE on an IP-less interface) can select a standalone NIC's IP such as `192.168.0.134` even though packets to the local Calico Pod never physically leave through that NIC.

### How Coordinator uses the host `RouteGet` result

During CNI ADD, Coordinator queries the host routing table with `netlink.RouteGet` (equivalent to `ip route get <podIP>`) for the Pod's IPs, and records each result's `routes[0].Src` — that is, the `src` reported by host `ip route get`, not `routes[0].Gw`. It also collects IPv4 and IPv6 addresses of host interfaces whose names do not match an exclusion list (`lo`, `veth*`, `cali*`, `docker*`, etc.). The first IPv4 address in this collected list becomes the IPv4 hijack gateway (`v4HijackRouteGw`).

Using that gateway, Coordinator programs routes for the synchronized overlay Pod CIDRs (`podCIDRType`), `serviceCIDR`, and `hijackCIDR`:

* **Underlay mode** (macvlan on Pod `eth0`, `veth0` created by Coordinator): for the first underlay interface, hijack routes are written to the Pod `main` table as `<cidr> via <v4HijackRouteGw> dev veth0 src <pod-eth0-macvlan-IPv4>`. Pod table `100` also gets `default via <v4HijackRouteGw> dev veth0` (selected by `fwmark 0x1`). Traffic to Calico CIDRs or Service CIDRs that matches these routes exits `veth0`, not `eth0`.
* **Overlay mode** (Calico on `eth0`, macvlan on `net1`, Coordinator chained on `net1`): when Coordinator is first invoked for the Pod, it writes `<cidr> via <v4HijackRouteGw> dev eth0 src <pod-eth0-calico-IPv4>` into the Pod `main` table (an existing identical-destination route in that table is kept unchanged). Unbound traffic to those destinations uses `eth0` with the Pod's Calico IP as source. Traffic explicitly sourced from `net1` is subject to the `from <net1-IP> lookup <policy-table>` rules installed by `tunePodRoutes`.
* **IPv6**: Coordinator does not set `src` on IPv6 routes, so kernel IPv6 source selection applies.
* Coordinator also adds `<hostIP>/32 dev <pod-iface> scope link src <pod-eth0-IPv4>` routes for the collected host IPs (so gateway IPs are reachable on-link) and installs **permanent static neighbor entries** on Pod `eth0` (overlay mode) or `veth0` (underlay mode) mapping each collected host IP to the host-side veth MAC (`cali...` peer in overlay mode, `veth<containerID-prefix>` in underlay mode).
* On the host, Coordinator adds `<pod-IP>/32 dev <host-veth>` (with no `src`) to `hostRuleTable` (default `500`) and a `from all lookup 500` rule, so replies addressed to the Pod's underlay IP are returned over the virtual interface.

Therefore, if host `ip r get <podIP>` returns `src 192.168.0.134`, that address can appear in the Pod's routes as `via 192.168.0.134` (and in a `/32` host-IP route), **not** as the packet source IP:

* Packets matching the hijack routes still exit the Pod's `eth0` or `veth0` with a virtual interface L2 destination (permanent neighbor entry -> host-side veth MAC). They traverse the virtual veth pair directly into the host network stack and do **not** physically transmit on the NIC that owns `192.168.0.134`.
* The IPv4 packet source before host NAT is the Pod IP from the route `src` (or a source explicitly bound by the application).
* Coordinator computes and installs these routes and neighbors at CNI ADD time. Later changes on the host or in Calico do not rewrite routes inside already-running Pods; restart/recreate the Pods to pick up a changed gateway.

### What happens when the non-bonded NIC fails?

Failure of the NIC owning `192.168.0.134` does **not** automatically break all Pod-to-Calico/Service forwarding through Coordinator. The impact depends on how that IP is used:

| Where `192.168.0.134` is used | Mechanism | NIC link down (`ip link set down`), IP still configured | IP `192.168.0.134` removed from the host (or flushed by NetworkManager) |
|---|---|---|---|
| `via 192.168.0.134` in Pod hijack routes to Calico/Service CIDRs | `via` is resolved by a permanent static neighbor entry to the host-side veth MAC; packets cross the veth pair to the host | Still works. Forward path does not use the physical NIC, and `via` neighbor resolution is static | Still reaches the host network stack for forwarding, provided Pod `eth0`/`veth0` and host forwarding are healthy. Packets still keep their Pod source IP unless SNATed by host NAT rules |
| Pod traffic whose **destination IP** is `192.168.0.134` itself (for example, a host service or NodePort reached specifically at `192.168.0.134`) | Packet addressed to a host IP; Pod has a `/32` route to it via the host veth | Usually still works for traffic arriving over the veth, because the host still treats `192.168.0.134` as a local address | Breaks or stops terminating locally, because the host no longer owns `192.168.0.134`. Use a reachable bond0 IP or Service ClusterIP for host-facing endpoints instead |
| `src` in host `ip r get <local-calico-pod>` (`dev cali...`) | Kernel preferred source for host-originated packets when no `src` hint is pinned on the route | Still selected; packets and replies traverse the local `cali...` veth and host local-address delivery, so they can continue to work | New unpinned route lookups re-select a remaining host IP (for example `10.0.129.8` on `bond0` when `192.168.0.134` is gone); existing host sockets already bound to `192.168.0.134` cannot keep using the removed address |
| Source address after host **MASQUERADE** on egress `cali...` (for example kube-proxy Service SNAT for sources outside `clusterCIDR`, or `masqueradeAll`) | Kernel `nf_nat_masquerade_ipv4` calls `inet_select_addr(out, ...)`, which ignores route `src` hints and can fall back to `192.168.0.134` on an IP-less `cali...` interface | Still selects `192.168.0.134` while that IP remains assigned | Existing conntracks SNATed to `192.168.0.134` retain a stale NAT source and time out/fail (conntrack cleanup keys on the egress interface, so removing the address on a different NIC does not reliably flush them immediately). New connections re-run `inet_select_addr` and pick a currently available host IP (such as `bond0` IP in a two-NIC host); its return-path reachability depends on topology |

Three additional failure domains must be checked independently of Coordinator:

* **Cross-node return paths for SNAT source addresses**: if packets leave the node toward a remote Calico endpoint with SNAT source `192.168.0.134` (an IP on a separate non-bonded subnet), the remote side must have a route back to `192.168.0.0/24` that returns through this host symmetrically. If remote return traffic is routed to another NIC or another gateway, traffic can fail even before a link failure. When the egress interface itself is `bond0`, MASQUERADE normally selects `bond0`'s own IP (`10.0.129.8`).
* **Calico's own node IP**: `calicoctl get node <nodename> -o yaml` (`spec.bgp.ipv4Address`, selected by `IP_AUTODETECTION_METHOD` or the `IP` setting of `calico/node`) is used for BGP next-hops or tunnel endpoints across nodes. If that IP is also on the non-bonded `192.168.0.134` NIC, losing the NIC breaks Calico's cross-node fabric regardless of Spiderpool. For HA, configure Calico's `IP_AUTODETECTION_METHOD` to select a bonded interface or subnet (for example `interface=bond0` or `cidr=10.0.129.0/24`, or `kubernetes-internal-ip` when the node `InternalIP` is on `bond0`) and restart/verify `calico-node` convergence. Note that `IP_AUTODETECTION_METHOD` controls Calico's node IP, not `cali...` route `src` hints or host MASQUERADE source selection.
* **Spiderpool's underlay parent interface (master)**: `SpiderMultusConfig spec.macvlan.master` (or NAD `master`). If the macvlan master itself is the non-bonded NIC, Pod underlay traffic directly dependent on that master is interrupted by its physical failure. Use a bonded master (a pre-configured bond interface, or multiple `master` entries with `ifacer` bond configuration) for workloads that need NIC redundancy.

### Using `FelixConfiguration` `deviceRouteSourceAddress`

Setting Calico's `FelixConfiguration.spec.deviceRouteSourceAddress` to a bonded NIC IP is compatible with Spiderpool Coordinator, **provided you understand what it changes and apply it per node**. It is a route source-hint setting, not a general SNAT source setting.

What `deviceRouteSourceAddress` does:

* Sets the `src` attribute on main-table device routes programmed by Felix's route table (for example local workload routes `dev cali...` and Felix-programmed VXLAN routes). It does not set `src` on BIRD-programmed BGP routes (`proto bird`).
* Makes `ip route show` and `ip route get` display that IP as `src`, and makes host-originated packets without an explicit source IP use it (unless the packets are matched by a MASQUERADE rule, which overrides the source with `inet_select_addr`).
* Because Coordinator derives `v4HijackRouteGw` from `RouteGet(podIP).Src` on the host, setting `deviceRouteSourceAddress` to `<bond0 IP>` on the local `cali...` routes causes Coordinator to choose `<bond0 IP>` as `v4HijackRouteGw` for **Pods created or restarted afterward**. Their new `via <gw>` hijack routes and `/32` gateway routes then reference `<bond0 IP>` instead of `192.168.0.134` (still mapped to the host veth MAC by static neighbor entries).

What `deviceRouteSourceAddress` does **not** do:

* It does not rewrite the source IP of forwarded Pod packets that are not SNATed.
* It does not change the source IP chosen by iptables/nftables `MASQUERADE`. If `192.168.0.134` comes from host SNAT rather than only host route lookup or Pod `via` routes, `deviceRouteSourceAddress` alone will not stop MASQUERADE from using it.
* It does not update `via` routes already installed in existing Pods; recreate or restart the Pods for the new gateway choice to take effect.
* It applies only to IPv4 (`deviceRouteSourceAddress`). Use `deviceRouteSourceAddressIPv6` separately for IPv6.

Important constraints and caveats:

**1. The address must exist locally on each node, so use per-node configuration.**

The Linux kernel requires a route's preferred source to be a local address (`RTN_LOCAL` in the local table) on that node. If you put one node's specific bond0 IP (for example `10.0.129.8`) into the global `FelixConfiguration` named `default`, nodes that do not own `10.0.129.8` will fail to program Felix's device routes with that `src`. Instead, create one `FelixConfiguration` named `node.<nodename>` per node, where `<nodename>` is the Calico node name (by default the Kubernetes node name).

For standard Calico CRDs applied with `kubectl apply` (`crd.projectcalico.org/v1`):

    apiVersion: crd.projectcalico.org/v1
    kind: FelixConfiguration
    metadata:
      # Repeat once per node with name "node.<that node's name>".
      name: node.<NODE_NAME>
    spec:
      # Must be an IPv4 address assigned on this node (for example 10.0.129.8).
      deviceRouteSourceAddress: "<BOND0_IPV4>"

If you apply the manifest with `calicoctl apply -f` instead of `kubectl apply`, use `apiVersion: projectcalico.org/v3`.

**2. If the pinned IP itself disappears, lookups using it stop resolving.**

Unlike an unpinned route whose `src` the kernel re-selects when an address disappears, removing the configured `deviceRouteSourceAddress` from the host causes the kernel to invalidate/remove routes referencing it as preferred source, resulting in `Network is unreachable` for those route lookups until the IP and route are restored. Bonding keeps `bond0` and its IP up when a member NIC fails, but not if `bond0` itself is deleted or its IP is manually removed.

**3. Dataplane scope.**

The behavior above describes the standard Linux routing dataplane (iptables/nftables). Calico's eBPF dataplane (`bpfEnabled: true`) and IPVS-based Service load balancing program routes and NAT differently; verify actual packet sources on those dataplanes with `conntrack` and `tcpdump` rather than assuming this hint applies to all SNAT paths.

Spiderpool currently does not provide a Coordinator option to automatically prefer a bonded/HA NIC IP for either `v4HijackRouteGw` or host SNAT. Use Calico Felix per-node route hints, Calico `IP_AUTODETECTION_METHOD`, bonded underlay masters, and kube-proxy/Calico NAT policy to place traffic on bonded interfaces.

### Verification checklist

Do not verify only with `ip r get` on the node. Check the Pod, the installed route entries, and actual packets/conntrack state:

**1. Compare installed route entries and host route lookups on the node.**

    ip -4 -br addr
    ip link
    ip route show table main
    ip route get <target-ip>
    # Lookup with an explicit local source IP (must be an IP assigned on this node):
    ip route get <target-ip> from <local-source-ip>

If `ip route get` shows `src 192.168.0.134` while `ip route show table main` has no `src` on the matching route, `192.168.0.134` is a runtime kernel source choice, not a pinned route attribute.

**2. Check routes, rules, and static neighbors inside the Pod.**

    kubectl exec <pod> -- ip route get <service-clusterip>
    kubectl exec <pod> -- ip route get <calico-pod-ip>
    kubectl exec <pod> -- ip route
    kubectl exec <pod> -- ip rule
    kubectl exec <pod> -- ip neigh
    kubectl exec <pod> -- ip route show table 100

On IPv4 hijack routes, confirm `src` is the Pod's `eth0` IP. Confirm `via <gw>` has a `PERMANENT` neighbor entry pointing to the host veth MAC (you can check the host veth MAC on the node with `ip link show <host-veth>`). For a hijack gateway that is still `192.168.0.134` after applying `deviceRouteSourceAddress`, restart the Pod so CNI ADD recomputes `v4HijackRouteGw`.

**3. Confirm the actual post-SNAT source on the node.**

Generate continuous test traffic from the workload Pod to the ClusterIP and to local/remote Calico Pod IPs, and run:

    conntrack -L | grep <backend-pod-ip>
    tcpdump -ni <egress-interface> host <backend-pod-ip>

* In `conntrack -L` output, compare the original tuple `src=A dst=B` with the reply tuple. The destination IP of the reply tuple is the source IP after SNAT (`A` itself if no SNAT occurred).
* On an egress interface, `tcpdump` shows the source IP actually delivered toward the backend after host NAT. Check which interface is used with `ip route get <backend-pod-ip>` (`cali...` for a local backend, `bond0` or a tunnel interface such as `vxlan.calico`/`tunl0` for remote backends).
* Inspect NAT rules involved in your kube-proxy/Calico mode, for example `iptables-save -t nat | grep -E 'MASQUERADE|SNAT'` (and corresponding `nft` rules if your environment uses native nftables rules).

**4. Test failover separately for existing and new connections.**

Keep long-lived connections (such as a persistent HTTP stream or ping session) running alongside periodic new connections while failing the standalone NIC. First test `ip link set dev <nic> down` (link state only, IP kept), and then test how your host network manager behaves when it removes the IP on link loss. Verify both whether new connections recover and whether existing conntracks still reference the removed source IP.

If strict source-IP pinning for host SNAT is required for a specific traffic class, an administrator-managed `SNAT --to-source <bond0 IP>` NAT rule (ordered so it is matched before any competing MASQUERADE rule on `NEW` connections, because the first matching NAT rule determines the mapping) can be used at the OS level and must be persisted across reboots and verified with `conntrack`/`tcpdump`. Spiderpool does not manage such rules, and putting Calico's fabric and Spiderpool's underlay masters on bonded interfaces is generally simpler and less error-prone.

## Conclusion

The following table summarizes the verified connectivity and troubleshooting conclusions for Calico, Macvlan, and Calico+Macvlan multi-NIC Pods.

| Scenario | Result | Failure point if not connected | Workaround or requirement |
|-|-|-|-|
| Calico Pod accesses Calico Pod IP | ✅ Connected | N/A | No extra configuration. |
| Macvlan Pod accesses Macvlan Pod IP in the same subnet | ✅ Connected | N/A | Use direct Macvlan forwarding. |
| Local node accesses Macvlan Pod IP, or Macvlan Pod accesses the local node | ✅ Connected | N/A | Requires Spiderpool's veth route tuning between the Pod and the local node. |
| Macvlan Pod accesses Calico Pod IP | ✅ Connected after the kube-proxy workaround on affected clusters | kube-proxy may install `KUBE-FORWARD` `ctstate INVALID -j DROP` and drop packets for asymmetric TCP paths. | Set `net.netfilter.nf_conntrack_tcp_be_liberal=1` on every node and restart kube-proxy. Kubernetes v1.29 or later is required for kube-proxy to skip installing the INVALID drop rule when this sysctl is enabled. |
| Macvlan Pod accesses Service for a Calico Pod | ✅ Connected after the kube-proxy workaround on affected clusters | Same kube-proxy INVALID drop issue may affect asymmetric traffic. | Use the same kube-proxy workaround. |
| Calico Pod accesses Macvlan Pod IP | ⚠️ Topology-dependent | Cross-node direct Pod-IP access can time out in kind when the request and response paths are not symmetric. | Prefer Service access for Calico-to-underlay traffic, or verify the exact node and underlay route topology. |
| Calico Pod accesses Service for a Macvlan Pod | ⚠️ Topology-dependent for single-underlay backends | In kind, Service traffic to a cross-node single-underlay backend can be SNATed to the per-node veth peer address and reset on the backend node. | Verify the exact Service path before attributing the failure to route tuning. |
| Calico+Macvlan multi-NIC Pod accesses Calico Pod IP | ✅ Connected | N/A | Use the Calico interface and Calico routes. |
| Calico+Macvlan multi-NIC Pod accesses Macvlan Pod IP | ✅ Connected | N/A | Use the Macvlan interface and the direct Macvlan subnet route. |
| Macvlan Pod accesses the Macvlan IP of a Calico+Macvlan multi-NIC Pod | ✅ Connected | N/A | Prefer this path when the client is in the same Macvlan subnet. |
| Macvlan Pod accesses Service for a Calico+Macvlan multi-NIC Pod | ✅ Connected | N/A | Prefer Service access when the client should not depend on a specific Pod interface IP. |
| Macvlan Pod accesses the Calico IP of a Calico+Macvlan multi-NIC Pod in the same Macvlan subnet | ⚠️ May fail | ACK/HTTP packets return to the multi-NIC Pod's node through the Calico tunnel, then Calico workload endpoint rules may drop them as `ctstate INVALID` before delivery to the Pod. | Prefer the multi-NIC Pod's Macvlan IP or Service. If direct access to the Calico IP is required, set Calico Felix `disableConntrackInvalidCheck: true` after evaluating the cluster-level impact. |
| Node or external client in the same underlay network accesses NodePort for a Calico+Macvlan Pod | ✅ Connected with route tuning | Response packets may leave from the wrong Pod interface if policy routes are not tuned. | Requires Spiderpool's policy route tuning for NodePort return traffic. |
| Node or external client in the same underlay network accesses NodePort for a single Macvlan Pod | ⚠️ Topology-dependent | The result depends on which node receives the NodePort traffic and where the backend Pod runs. | Verify the exact node and backend placement before attributing the failure to route tuning. |

The following table summarizes the verified behavior after underlay policy route tables stopped copying synchronized Kubernetes or hijack routes:

| Test item | Result | Notes |
|-|-|-|
| Single-underlay Pod route state | table 100 keeps only the veth default route. No `from <underlay-ip> lookup 100` rule is added in single-underlay mode. | This matches the single-underlay behavior: route copying into table 100 is separate from source-based underlay rule creation. |
| Single-underlay Pod accesses Calico Pod IP or Calico Service | ✅ Connected | Verified from same-node source Pods with the kube-proxy INVALID workaround applied. |
| Calico or Calico+Macvlan Pod accesses single-underlay Pod IP | ⚠️ Topology-dependent | Same-node access was connected. Cross-node direct Pod-IP access timed out in the kind topology. Prefer Service access. |
| Calico or Calico+Macvlan Pod accesses single-underlay Pod Service | ⚠️ Topology-dependent | Packet capture showed the request was SNATed to the per-node veth peer address, and the backend node reset the SYN-ACK path. |
| Node or external underlay client accesses single-underlay Pod NodePort | ⚠️ Topology-dependent | The result depends on the NodePort receiving node and backend placement. Do not attribute the observed behavior to route tuning without packet-path verification. |
| Calico+Macvlan Pod route state | table 100 keeps only net1 default and direct subnet routes. The main table still keeps the direct underlay subnet route. | Custom routes with a gateway are not kept in the main table by the direct-route preservation logic. |
| Macvlan Pod accesses Calico+Macvlan Pod Macvlan IP or Service | ✅ Connected | Verified with the Calico+Macvlan Pod underlay NIC in `172.100.0.0/16`. |
| Macvlan Pod accesses Calico+Macvlan Pod Calico IP in the same Macvlan subnet | ⚠️ May fail | The failure is caused by Calico workload endpoint `ctstate INVALID` handling. |

Legend:

* ✅: Verified or expected to work with the documented Spiderpool route tuning.
* ⚠️: Works only with additional constraints or configuration.
* Kube-proxy INVALID-drop workaround and Calico `disableConntrackInvalidCheck: true` solve different drop points. The former removes kube-proxy's `KUBE-FORWARD` INVALID drop rule; the latter removes Calico workload endpoint INVALID drop rules.
* Underlay policy route tables do not receive synchronized Kubernetes or hijack routes. In single-underlay mode, the tested Pod-IP and Service paths did not show a connectivity difference caused by this route-table behavior alone; verify the full packet path before attributing Service or NodePort failures to it.
