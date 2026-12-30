# Calico + Macvlan 多 CNI 数据转发流程

**简体中文** | [**English**](./multi_cni_coexist.md)

## 背景

CNI 作为 Kubernetes 的集群中重要的组件。一般情况下，都会部署一个 CNI(比如 Calico)，由它负责集群网络的连通性。有些时候一些终端用户基于性能、安全等的考虑，会在集群中使用多种类型的 CNI，比如 Underlay 类型的 Macvlan CNI。此时一个集群就可能存在多种 CNI 类型的 Pod，不同类型的 Pod 分别适用于不同的场景：

* 单 Calico 网卡的 Pod: 如 CoreDNS 等系统组件，没有固定 IP 的需求，也不需要南北向流量通信，只存在集群东西向流量通信的需求。
* 单 Macvlan 网卡的 Pod: 适用于对性能，安全有特殊要求的应用，或需要以 Pod IP 直接南北向流量通信的传统上云应用。
* Calico 和 Macvlan 网卡的多网卡 Pod：同时兼顾上面二者的需求。既需要以固定的 Pod IP 访问集群南北向流量，又需要访问集群东西向流量(比如和 Calico Pod 或 Service)。

另外，当多 CNI 的 Pod 存在于一个集群，实际上这个集群存在两种不同的数据转发方案: Underlay 和 Overlay。这可能会导致一些其他问题:

* 使用 Underlay 网络的 Pod 无法与集群中使用 Overlay 网络的 Pod 直接通信: 由于转发路径不一致，Overlay 网络常常需要经过节点作二次转发，但 Underlay 一般直接通过底层网关转发。所以当二者互相访问时，可能由于底层交换机未同步集群子网的路由导致丢包
* 双 CNI 可能会增加使用和运维复杂度，比如 IP 地址管理等

Spiderpool 这一套完整的 Underlay 网络解决方案可以解决当集群存在多种 CNI 时的互联互通问题，又可以减轻 IP 地址运维负担。下面我们将以 Calico 和 Macvlan 为例，介绍它们之间的数据转发流程。

## 快速开始

* Calico + Macvlan 多网卡快速开始可参考 [get-stared-calico](../usage/install/overlay/get-started-calico-zh_cn.md)
* 单 Macvlan 网卡可参考 [get-started-macvlan](../usage/install/underlay/get-started-macvlan-zh_CN.md)
* Underlay CNI 访问 Service 可参考 [underlay_cni_service](../usage/underlay_cni_service-zh_CN.md)
* 在节点同时存在独立（未 bond）网卡的场景下，`via` 下一跳、路由 `src` 与 SNAT 源地址的区别及多网卡故障影响，请参考[多网卡节点的源 IP 与下一跳选择](./multi_cni_coexist-zh_CN.md#source-ip-on-multi-nic-hosts)。

## 不同场景数据转发流程

* [Macvlan 访问 Macvlan Pod](#macvlan-pod-之间互相访问数据转发过程)

* [Macvlan Pod 访问 Macvlan Pod 的 Service](#macvlan-pod-访问-macvlan-pod-的-service)

* [Macvlan 访问 Calico 的 Pod](#macvlan-访问-calico-的-pod)

* [Macvlan Pod 访问 Calico Pod 的 Service](#macvlan-pod-访问-calico-pod-的-service)
* [Calico+Macvlan 多网卡 Pod 分别访问 Calico 和 Macvlan Pod](#calicomacvlan-多网卡的-pod-分别访问-calico-和-macvlan-pod)
* [Calico+macvlan 多网卡 Pod 访问 Service](#calicomacvlan-多网卡-pod-访问-service)
* [访问 Calico-Macvlan 多网卡 Pod 的 NodePort](#访问-calicomacvlan-多网卡-pod-的-nodeport)

下面介绍几种典型的通信场景:

### Macvlan Pod 之间互相访问数据转发过程

![Macvlan Pod 互访流程](../images/macvlan-macvlan.png)

#### Macvlan 访问同子网 Pod

如 `图1` `标号2`，Macvlan Pod1(172.16.1.3) 通过 Macvlan Bridge 模式机制直接访问 Macvlan Pod2(172.16.1.2), 不管是否为同节点还是不同节点，都不需要经过网关转发。

#### Macvlan 访问不同子网的 Pod

如 `图1` `标号1`, Macvlan Pod1(172.16.1.2) 访问跨网段跨节点的 Macvlan Pod2(172.16.2.100) 或访问跨网段但同节点的 Macvlan Pod3(172.17.1.100)。由于是不同网段，都需要经过网关转发。

#### Macvlan Pod 访问 本地节点

如 `图1` `标号3`: 由于 Macvlan bridge 机制，Macvlan 子接口不能直接跟 Master 接口通信。所以我们在 Macvlan Pod(如 172.17.1.100) 创建了一个 veth 网卡，并在 Pod 和节点分别设置路由，解决不能通信的问题。节点(172.17.1.1)访问 Macvlan Pod（172.17.1.100） 根据节点 table500 中的路由，从 vethxxx 发转发到 Pod 的网络命名空间。

        # pod network namespace
        ~# ip r 
        172.17.1.1 dev veth0 
        # host network namespace
        ~# ip r show table 500
        172.17.1.100 dev vethxxx

### Macvlan Pod 访问 Macvlan Pod 的 Service

![Macvlan Pod 访问 Macvlan Pod 的 Service](../images/macvlan-macvlan-service.png)

*访问 ClusterIP(如 `图2黑色线所示`)*:

* Macvlan Pod（172.17.1.100）访问 ClusterIP（10.233.0.100）的数据包匹配 Pod 内部路由，通过 veth0 网卡转发到节点
  
        # pod network namespace
        ~# ip r 
        10.233.0.0/18 dev veth0 
   

* 经过节点 Kube-proxy 设置的 Service DNAT 规则，将 ClusterIP（10.233.0.100）解析为目标 Macvlan Pod（172.17.1.200）, 经过节点间的网络将数据包转发到 172.17.1.200。此时数据包的源地址已被 SNAT 为节点IP：172.17.1.1。
* 到达节点 Node2（172.17.1.2），通过主机上 table500 的路由表，将数据包通过 vethxx 转发到目标 Pod（172.17.1.200）。
* 目标 Pod（172.17.1.200）发出响应报文时，其目标地址是节点 Node1 的地址：172.17.1.1, 所以响应报文从 veth0 发出，经过节点网络发送回 Node1 节点。经过 Node1 节点上 Kube-proxy 的 iptables 规则，将源地址还原为 ClusterIP (10.233.0.100), 目标地址还原为 Macvlan Pod（172.17.1.100）。
* 经过主机上设置的 table500 路由表，将响应报文通过 vethxx 网卡转发到源 Pod（172.17.1.100），整个访问过程结束。

*访问 NodePort Service(如 `图2` 红色线所示)*

> 重点介绍 NodePort Service 配置 ExternalTrafficPolicy=Local 的场景.

* 集群外一个客户端：1.1.1.1 访问 NodePort: 172.17.1.1:32456。 数据包首先通过外部路由到达节点 Node1(172.17.1.1)。
* 经过主机上 Kube-proxy 设置的 iptables DNAT 规则, 将目标地址改写为 Macvlan Pod(172.17.1.100), 经过主机上 table500 的路由表，将数据包通过 vethxx 转发到目标 Pod。
* 当 Pod 发出响应报文时，看到的目标地址是 1.1.1.1，将会匹配到 Pod 的默认路由，则从 eth0 转发出去，导致访问不通。Spiderpool 通过在 Pod 的网络命名空间设置以下的 iptables 规则和策略路由，使 veth0 接收的 NodePort 流量仍然从 veth0 转发到节点上。

        # pod network namespace
        iptables -i veth0 --set-xmark 0x1 ...
        ~# ip rule 
        from all fwmark 0x1 lookup 100
        ~# ip r show table 100
        default dev veth0


* 经过节点上的网络协议栈，将数据包的源地址改为节点的 IP(172.17.1.1)，再通过集群外的路由，将数据包发送至客户端(1.1.1.1),整个访问结束。

### Macvlan 访问 Calico 的 Pod

![macvlan-calico-pod](../images/macvlan-calico.png)

主要分为以下三种情况：

*Macvlan Pod 访问同节点的 Calico Pod(如 `图3的线路1`)*:

* Macvlan Pod（172.16.100.2）访问 Calico Pod（10.233.100.3/18），数据包匹配 Pod 中路由(`10.233.64.0/18 via veth0`), 将数据包从 veth0 网卡转发到节点上。
* 数据包匹配节点上： Calico 的虚拟路由(`10.233.100.3 dev calixxx`) 将数据包通过 Calico 虚拟网卡转发到 Calico Pod(10.233.100.3)。
* 响应报文通过 Calico 虚拟网卡(calixxx)发送到节点上，由于目标地址为 Macvlan Pod(172.16.100.2)，匹配路由(`172.16.100.2 dev vethxxx table 500`) 转发到 Macvlan Pod，整个访问结束。

*Macvlan Pod 跨节点访问 Calico Pod(节点同网段，如图三中：2->2.1):*

* Macvlan Pod（172.16.100.2）访问 Calico Pod（10.233.200.2/18），数据包匹配 Pod 中路由(`10.233.64.0/18 via veth0`), 将数据包从 veth0 网卡转发到节点上。
* 经过节点之间的 Calico 路由，将数据包转发到对端节点(172.16.1.3)。由于目的地址是: 10.233.200.2, 匹配到节点的 Calico 路由(`10.233.100.2 dev calixxx`) 将数据包通过 Calico 虚拟网卡转发到 Calico Pod(10.233.100.2)。
* 由于数据包最原始的源地址为 Macvlan Pod(172.16.100.2), 所以 Calico Pod 会将响应报文先转发到本节点(172.16.1.3)上，然后将响应报文直接转发到 Macvlan Pod(172.16.100.2),而不会经过节点转发，导致了数据包来回转发路径不一致，可能会被内核认为其数据包的 conntrack 的 state 为 invalid，会被 kube-proxy 的一条 iptables 规则丢弃:

        ~# iptables-save  -t filter | grep '--ctstate INVALID -j DROP'
        iptables -A FORWARD -m conntrack --ctstate INVALID -j DROP

该规则原是为了解决 [#Issue74839](https://github.com/kubernetes/kubernetes/issues/74839) 提出的问题，因为 某些 tcp 报文大小超出窗口限制，导致被内核标记其 conntrack 的 state 为 invalid，从而导致整个 tcp 链接被 reset。于是 k8s 社区通过下发这条规则来解决这个问题，但这条规则可能会影响此场景中数据包来回不一致的情况。如社区有相关的 issue 报告：[#Issue117924](https://github.com/kubernetes/kubernetes/issues/117924), [#Issue94861](https://github.com/kubernetes/kubernetes/issues/94861),[#Issue177](https://github.com/spidernet-io/cni-plugins/issues/177)等。

我们通过推动社区修复此了问题，最终在 [only drop invalid cstate packets if non liberal](https://github.com/kubernetes/kubernetes/pull/120412) 得到解决，kubernetes 版本为 v1.29。我们需要确保设置每个节点的 sysctl 参数: `sysctl -w net.netfilter.nf_conntrack_tcp_be_liberal=1`，并且重启 Kube-proxy，这样 kube-proxy 就不会下发这条 drop 规则，也就不会影响到单 Macvlan pod 与单 Calico pod 之间的通信。

执行完毕后，检查节点是否还存在这条 drop 规则，如果没有输出说明正常。否则请检查 sysctl 是否正确设置以及是否重启 kube-proxy。

        ~# iptables-save -t filter | grep '--ctstate INVALID -j DROP'

> 注意： 必须确保 k8s 版本大于 v1.29。如果您的 k8s 版本小于 v1.29, 该问题无法规避。

#### Macvlan Pod 访问 Calico+Macvlan 多网卡 Pod 的 Calico IP

当单 Macvlan Pod 访问 Calico+Macvlan 多网卡 Pod 的 Calico IP 时，结果取决于多网卡 Pod 内部选择的回包路径。

例如，Macvlan Pod 为 `172.100.0.201`，多网卡 Pod 的网络如下：

* Calico 网卡 `eth0`: `10.233.106.188`
* Macvlan 网卡 `net1`: `172.100.0.202/16`
* main 路由表保留 Macvlan 直连子网路由：`172.100.0.0/16 dev net1`

请求报文会通过 Calico 路径进入多网卡 Pod：

    172.100.0.201 -> 10.233.106.188

但是响应报文会匹配 Pod main 路由表中的直连路由，并从 `net1` 发出：

    10.233.106.188 -> 172.100.0.201 dev net1

此时 Macvlan Pod 可以收到 SYN-ACK，并继续发送 ACK 和 HTTP 数据。真正的丢包点发生在多网卡 Pod 所在节点上：ACK/HTTP 报文通过 Calico tunnel 回到该节点后，在进入 Pod 的 Calico workload 链之前被丢弃。该节点上的连接可能停留在 `SYN_SENT [UNREPLIED]`，报文可能命中类似如下规则：

    cali-tw-<workload> -m conntrack --ctstate INVALID -j DROP

这与上文的 kube-proxy `KUBE-FORWARD` INVALID drop 问题不同。设置 `net.netfilter.nf_conntrack_tcp_be_liberal=1` 并重启 kube-proxy 可以移除 kube-proxy 的规则，但不会移除 Calico workload endpoint 的 INVALID 检查。

可以通过以下方式规避该场景：

* 当客户端与多网卡 Pod 的 Macvlan 网卡在同一 Underlay 子网时，优先访问多网卡 Pod 的 Macvlan IP。
* 优先通过 Service 访问多网卡 Pod。ClusterIP 访问经过 kube-proxy 处理，在该拓扑中验证可以正常工作。
* 如果必须支持这种非对称的 Pod IP 直连路径，可以设置 Calico Felix 配置 `disableConntrackInvalidCheck: true`。该配置会移除 Calico workload endpoint 的 `ctstate INVALID` drop 规则，但这是集群级别的 Calico 行为变更，生产环境启用前需要评估影响。

示例：

    apiVersion: crd.projectcalico.org/v1
    kind: FelixConfiguration
    metadata:
      name: default
    spec:
      disableConntrackInvalidCheck: true

### Macvlan Pod 访问 Calico Pod 的 Service

![macvlan-calico-service](../images/macvlan-calico-service.png)

* Macvlan Pod(172.16.100.2) 插入一条 劫持 service 流量的路由, 使 Pod 访问 ClusterIP(10.233.0.100) 的时候，数据包通过 veth0 网卡转发到节点 Node1(172.16.1.2)。

        ～# ip r
        10.233.0.0/18 via 10.7.168.71 dev veth0 src 172.16.100.2

* 当数据包转发到节点 Node1(172.16.1.2) 之后，经过主机网络协议栈的 kube-proxy 将 clusterip 转换为 Calico Pod 的 IP：10.233.200.2。 随后通过 Calico 设置的隧道路由转发到节点 Node2(172.16.1.3)。注意当请求数据包从节点 node3 发出时，其源地址会被 SNAT 为的节点 Node1 的 IP(172.16.1.2)。这确保回复数据包能够原路返回，而不会出现 Macvlan Pod 访问 Calico Pod 可能出现来回路径不一致的问题。这样请求数据包转发到主机 Node2 后，通过节点上 calixxx 虚拟网卡转发到了 Calico Pod（10.233.200.2）。

* Calico Pod（10.233.200.2）将回复报文转发到节点 Node2。此时回复数据包的目标地址为节点 Node1(172.16.1.2)，所以通过节点路由转发到 Node1。随后通过 Kube-proxy 将目标地址改写为 Macvlan Pod 的 IP： 172.16.100.2，源地址改为 ClusterIP(10.233.0.100)。随后匹配主机上设置的路由 table500(`172.16.100.2 dev vethxxx table 500`)，将数据包发送到 Macvlan Pod, 整个访问结束。

### Calico+Macvlan 多网卡的 Pod 分别访问 Calico 和 Macvlan Pod

![calico-macvlan-pod](../images/macvlan-overlay.png)

如 `图4` 所示：节点 Node1 的 Calico-Macvlan Pod (同时具备 calico 和 macvlan 网卡的 pod，节点 Node2 运行了 Macvlan Pod（只具备 macvlan 的网卡）和 Calico Pod（只具备 calico 的网卡）。

*Calico + Macvlan 多网卡 Pod 访问 Calico Pod(如图4红色线段所示):*

* Calico-Macvlan Pod 具备两张网卡，Spiderpool 协调多张网卡的路由，使 Pod 接入 Overlay 和 Underlay 两种网络。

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

* 当 Calico-Macvlan Pod 访问 Calico Pod（10.233.100.4），匹配 Pod 的路由(`10.233.64.0/18 dev eth0`) 通过 eth0 将数据包发送到节点 Node1(172.16.1.1)，源地址为 Calico 网卡的 IP(10.233.100.3)。由于目标地址为 10.233.100.4，所以会通过节点间的 Calico 网络，将数据包转发到节点 Node2(172.16.1.2)，最终转发到 Calico Pod 中。
* Calico Pod 在发出回复报文时，此时的目标地址是 Calico-Macvlan Pod 的 calico 网卡 ip （10.233.100.3），此过程如 Calico Pod 之间的互相访问一样，通过 Calico 节点路由将回复报文转发到节点 Node1, 然后通过 Calico 的虚拟路由转发到 Calico-Macvlan Pod 中，整个访问结束。

*Calico + Macvlan 多网卡 Pod 访问 Macvlan Pod(如图4黑色线段所示):*

* Calico-Macvlan Pod 具备两张网卡，Spiderpool 协调多张网卡的路由，使 Pod 同时接入 Overlay 和 Underlay 两种网络。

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

* 当 Calico-Macvlan Pod 访问 Macvlan Pod（172.16.100.3），数据包匹配路由(`172.16.0.0/16 dev net1`)， 通过 Pod 的 macvlan 网卡 `net1` 发送出去。
* 通过 Underlay 网络直接转发到节点 Node2 的 Macvlan Pod（172.16.100.3）
* Macvlan Pod（172.16.100.3）发出回复报文时，由于目标地址是：172.16.100.2，再次通过 Underlay 网络将数据包发送到 Calico-Macvlan Pod中，整个访问结束。

### Calico+macvlan 多网卡 Pod 访问 Service

![calico-macvlan-service](../images/calico-macvlan-nodeport.png)

节点 Node1 分别运行 Macvlan Pod（只具备一张 Macvlan 网卡：172.16.100.3）和 Calico Pod（只具备一张 Calico 网卡：10.233.100.4）。

节点 Node2 运行一个 Macvlan-Calico 多网卡 Pod（同时具备一张 Calico 网卡：10.233.100.3 和 一张 Macvlan 网卡：172.16.100.2）

Calico-Macvlan 多网卡 Pod 访问 ClusterIP（endpoint 使用 Calico 网络):

如 `图5` 的蓝色箭头所示：

* 根据 Pod 中路由，访问 ClusterIP 的流量通过 eth0 转发到节点 Node2 上。随后经过节点上的 kube-proxy 解析其目标 clusterip 地址为 Calico Pod 的 IP: 10.233.100.4, 随后通过 calico 设置的节点路由转发到目标主机 Node1，最后通过 calixxx 虚拟网卡，转发到 Calico Pod 中。
* 回复报文通过 eth0 转发到节点 Node1 上，目标地址为 Calico-Macvlan Pod 的 Calico 网卡 IP： 10.233.100.3，再次通过节点间的 Calico 路由，转发到 Node2。随后 Node2 的 kube-proxy 将源地址改为 clusterip 的地址，随后通过 calixxx 虚拟网卡发送到 Calico-Macvlan Pod 中, 整个访问结束。

Calico-Macvlan 多网卡 Pod 访问 Macvlan Pod 的 ClusterIP：

如 `图5` 的红色箭头所示：

* 根据 Pod 中路由，访问 ClusterIP 的流量通过 eth0 转发到节点 Node2 上。随后经过节点上的 kube-proxy 解析其目标 clusterip 地址为 Macvlan Pod 的 IP: 172.16.100.3, 随后通过节点间路由，转发到目标主机 Node1。注意：数据包从节点 Node2 发出时，源地址已经被 SNAT 为： 172.16.1.3。
* 报文到达 Node1 后，通过节点上 vethxxx 虚拟网卡，最终转发到 Macvlan Pod 中。
* 发出响应报文时，由于目标地址为 Node2 的 IP，报文通过 eth0 直接转发到 Node2 上。经过 Node2 的 kube-proxy 将源地址改为 clusterip 的地址，目标地址改写 Calico-Macvlan Pod 的 calico ip（10.233.100.3）。最后通过 calixxx 虚拟网卡发送到 Calico-Macvlan Pod 中, 整个访问结束。

### 访问 Calico+Macvlan 多网卡 Pod 的 NodePort

如 `图5` 黑色箭头所示:

* 集群外客户端(172.16.1.100)访问 NodePort Service（172.16.1.3:32567），通过集群外路由将数据包转发到 Node2(172.1.6.1.3), 通过 Kube-proxy 设置的 iptables DNAT 规则，将目标地址改为： 10.233.100.3( Pod 的 Calico 网卡 IP)，随后通过 calixxx 虚拟网卡，转发到 Pod 中。
* Pod 发出响应报文时, 此时目标地址为： 172.16.1.100。直接将响应报文通过 net1（ Pod 的 macvlan 网卡的 IP）发送到 172.16.1.100。客户端收到报文发现五元组并不匹配，所以会将该报文直接丢弃。
* Spiderpool 为了解决这种由于非对称路由导致访问不通的问题，在 Pod 中调谐策略路由，确保访问 NodePort 的回复报文从 eth0 发出。

        ~# ip rule
        ...
        from 10.233.100.3 lookup 100
        ~# ip route show table 100
        default via 169.254.1.1 dev eth0

* 调谐策略路由后，回复报文从 eth0 发出到 Node2, 经过 Kube-proxy 将源地址改为 Node2 的 IP(172.16.1.3), 目标地址为： 172.16.1.100。经过集群外路由，回复报文到 172.16.1.100， 整个访问结束。

> 注意：非对称路由访问 NodePort 不通问题，只有当多网卡 Pod 的默认路由在 eth0 时才存在。如果默认路由在 net1, 不存在该问题。

## 多网卡节点的源 IP 与下一跳选择 { #source-ip-on-multi-nic-hosts }

在多网卡节点上（例如一块 bond 网卡 `bond0`，IP 为 `10.0.129.8`，另有一块未做 bond 的独立网卡，IP 为 `192.168.0.134`），你可能看到如下路由查询结果：

    $ ip r get 172.95.72.208
    172.95.72.208 dev cali2a18f34ffb4 src 192.168.0.134 uid 1000

    $ ip r get 172.96.86.96
    172.96.86.96 via 10.0.129.254 dev bond0 src 10.0.129.8

很容易把 `src 192.168.0.134` 理解为“Coordinator 强制把 Pod 流量 SNAT 成未 bond 网卡的 IP”。实际上需要区分三个不同的 IP 角色，并且 Coordinator 本身并不执行 SNAT。

### 区分下一跳网关、路由 `src` 和报文源地址

* **`via`（下一跳网关 IP）**：Pod 路由中的 `via` 只决定 Pod 如何解析该路由的二层下一跳邻居（MAC 地址），不会被写进报文头。
* **路由上的 `src`**：当发送方没有显式指定源 IP 时，内核使用的首选源地址。对于已经从主机转发且带有源 IP 的报文，路由上的 `src` 不会改写报文的源 IP。
* **链路上的实际报文源地址**：目的端实际看到的源 IP。对于 Pod 流量，除非主机上的 kube-proxy 或 Calico NAT（SNAT/MASQUERADE）将其改写，否则保持 Pod 的源 IP。Coordinator 自身**不配置任何 SNAT 或 MASQUERADE 规则**；它只在 underlay 模式下在 Pod 网络命名空间内配置 mangle 表的 `MARK`/`CONNMARK` 规则，用于让回复报文经 `veth0` 返回。

同时注意执行 `ip r get` 所在的网络命名空间：

* `cali2a18f34ffb4` 是 Calico 在**主机网络命名空间**中的工作负载网卡（veth 对的主机端）。在节点上执行 `ip r get <IP>` 查询的是主机路由，而不是 Pod 内部的路由。
* `ip route get <dst>` 执行一次实时路由查询，并打印内核为主机本地发出的流量所选择的源地址。即使已安装的路由本身没有 `src` 属性，输出中也会显示 `src ...`。如需查看已安装的路由表项本身，请使用 `ip route show table main`（在支持 `fibmatch` 的 iproute2 版本上也可使用 `ip route get <dst> fibmatch`）。
* 形如 `172.95.72.208 dev cali...` 的主机路由是通过虚拟 veth 对到达本机 Calico Pod 的。Calico 的 `cali...` 网卡通常不配置 IPv4 地址。当路由没有 `src` 提示时，内核的 `inet_select_addr()` 会回退到按网卡注册顺序遍历其他非 loopback 主机网卡来选择 IPv4 地址。因此，即使去往本地 Calico Pod 的报文并不会从物理上经过这块网卡，主机 `ip r get`（以及在没有 IP 的接口上做 MASQUERADE 时）也可能选中独立网卡的 IP，如 `192.168.0.134`。

### Coordinator 如何使用主机 `RouteGet` 的结果

在 CNI ADD 阶段，Coordinator 会针对 Pod 的 IP 在主机路由表中执行 `netlink.RouteGet`（等价于在节点上执行 `ip route get <podIP>`），并把结果的 `routes[0].Src`（即主机 `ip route get` 报告的 `src`，而不是 `routes[0].Gw`）记录下来；同时收集接口名不在排除列表（如 `lo`、`veth*`、`cali*`、`docker*` 等）中的主机网卡 IPv4 和 IPv6 地址。该列表中的第一个 IPv4 地址会成为 IPv4 hijack 网关（`v4HijackRouteGw`）。

基于这个网关，Coordinator 为同步的 overlay Pod CIDR（`podCIDRType`）、`serviceCIDR` 和 `hijackCIDR` 在 Pod 内配置路由：

* **Underlay 模式**（macvlan 在 Pod `eth0`，Coordinator 创建 `veth0`）：对于第一张 underlay 网卡，hijack 路由写入 Pod `main` 表，格式为 `<cidr> via <v4HijackRouteGw> dev veth0 src <pod-eth0-macvlan-IPv4>`。Pod table `100` 中还会写入 `default via <v4HijackRouteGw> dev veth0`（由 `fwmark 0x1` 选中）。匹配这些路由去往 Calico CIDR 或 Service CIDR 的流量从 `veth0` 转发，而不是 `eth0`。
* **Overlay 模式**（Calico 在 `eth0`，macvlan 在 `net1`，Coordinator 链式运行在 `net1` 上）：当 Coordinator 首次为该 Pod 执行时，会把 `<cidr> via <v4HijackRouteGw> dev eth0 src <pod-eth0-calico-IPv4>` 写入 Pod `main` 表（如果该表中已存在相同目的网段的路由，则保留原有路由不变）。未绑定其他源 IP 的普通流量访问这些目的地址时会走 `eth0`，源地址为 Pod 的 Calico IP。显式以 `net1` IP 为源地址发出的流量，则受 `tunePodRoutes` 配置的 `from <net1-IP> lookup <policy-table>` 规则约束。
* **IPv6**：Coordinator 不在 IPv6 路由上设置 `src`，IPv6 源地址选择由内核完成。
* Coordinator 还会为收集到的主机 IP 添加 `<hostIP>/32 dev <pod-iface> scope link src <pod-eth0-IPv4>` 路由（保证网关 IP 在直连链路上可达），并在 Pod 的 `eth0`（overlay 模式）或 `veth0`（underlay 模式）上配置**永久静态邻居表项**，把每个收集到的主机 IP 映射到主机侧 veth 的 MAC 地址（overlay 模式下为 `cali...` 对端网卡的 MAC，underlay 模式下为 `veth<containerID前11位>` 的 MAC）。
* 在主机上，Coordinator 会把 `<pod-IP>/32 dev <host-veth>`（不带 `src`）加入 `hostRuleTable`（默认 `500`）并添加 `from all lookup 500` 规则，使发往 Pod underlay IP 的回包从对应的虚拟网卡返回。

因此，如果主机 `ip r get <podIP>` 返回 `src 192.168.0.134`，该地址可能出现在 Pod 路由的 `via 192.168.0.134`（以及 `/32` 主机 IP 路由）中，**而不是**报文的源地址：

* 匹配 hijack 路由的报文仍然从 Pod 的 `eth0` 或 `veth0` 发出，二层目的 MAC 是虚拟网卡 MAC（永久邻居表项指向主机侧 veth 的 MAC）。报文直接穿过虚拟 veth 对进入主机网络协议栈，**不会**物理上从 `192.168.0.134` 所在的物理网卡发出。
* 在主机执行 NAT 之前，IPv4 报文的源地址是路由 `src` 中的 Pod IP（或应用显式绑定的源 IP）。
* Coordinator 在 CNI ADD 时计算并写入这些路由和邻居表项，后续主机或 Calico 侧的变化不会自动改写已在运行 Pod 内的路由。如果需要让修改后的网关生效，需要重启或重建 Pod。

### 未 bond 网卡故障时会发生什么？

`192.168.0.134` 所在网卡故障**不会**天然导致所有经 Coordinator 转发的 Pod 到 Calico/Service 流量中断。具体影响取决于这个 IP 的使用方式：

| `192.168.0.134` 出现的位置 | 机制 | 网卡链路 down（`ip link set down`）但 IP 仍保留在接口上 | `192.168.0.134` 从主机移除（或被 NetworkManager 清理） |
|---|---|---|---|
| Pod 访问 Calico/Service CIDR 的 hijack 路由中的 `via 192.168.0.134` | `via` 通过永久静态邻居表项解析到主机侧 veth 的 MAC，报文穿过 veth 对到达主机 | 不受影响。转发路径不经过物理网卡，`via` 的邻居解析也是静态的 | 只要 Pod `eth0`/`veth0` 和主机转发正常，报文仍能到达主机协议栈并被转发。除非主机 NAT 做了 SNAT，否则源 IP 仍是 Pod IP |
| Pod 以 `192.168.0.134` **本身**作为目的 IP 的流量（例如访问绑定在该 IP 上的主机服务或通过该 IP 访问 NodePort） | 目的地址是主机自身 IP；Pod 中有指向它的 `/32` 路由走主机 veth | 通常仍可工作：只要 IP 仍配置在主机上，经 veth 到达主机的报文仍会因主机 local 表而本地投递 | 会中断或不再由本机本地接收，因为主机已经不再拥有 `192.168.0.134`。访问主机侧端点时建议改用可达的 bond0 IP 或 Service ClusterIP |
| 主机 `ip r get <本地 Calico Pod IP>`（`dev cali...`）中的 `src` | 路由未固定 `src` 时，内核为主机本地发出的报文选择的首选源地址 | 仍会选中 `192.168.0.134`；报文和回包通过本机 `cali...` veth 及主机本地地址投递，通常仍能正常通信 | 新的未固定 `src` 路由查询会重新选择一个仍存在的 IP（例如两块网卡场景下改为 `bond0` 的 `10.0.129.8`）；已经绑定旧地址 `192.168.0.134` 的主机 socket 无法继续使用已删除的地址 |
| 从主机出接口 `cali...` 做 **MASQUERADE** 后的源地址（例如源 IP 不在 `clusterCIDR` 内时的 kube-proxy Service SNAT，或开启 `masqueradeAll`） | 内核 `nf_nat_masquerade_ipv4` 调用 `inet_select_addr(out, ...)`，忽略路由 `src` 提示，在无 IP 的 `cali...` 上可能回退选中 `192.168.0.134` | 只要 `192.168.0.134` 仍配置在接口上，就仍会选中它 | 已 SNAT 为 `192.168.0.134` 的存量 conntrack 会保留过期的 NAT 源地址直至超时/失败（conntrack 清理按出接口匹配，在另一张网卡上删除地址不一定会立即清除这些表项）。新建连接会重新执行 `inet_select_addr` 选择当前可用的主机 IP（两块网卡时会选到 `bond0` 的 IP）；其回程可达性取决于具体拓扑 |

还有三个独立于 Coordinator 的故障面需要单独检查：

* **跨节点 SNAT 源地址的回程路径**：如果报文 SNAT 后的源地址是另一网段的非 bond 网卡 IP `192.168.0.134`，然后经其他接口发往远端 Calico 后端，远端节点必须存在回到 `192.168.0.0/24` 且能对称回到本机的路由。如果远端回程流量被路由到另一块网卡或另一个网关，即使没有发生链路故障，跨节点通信也可能失败或不对称。当出接口本身就是 `bond0` 时，MASQUERADE 通常直接选中 `bond0` 自身的 IP（`10.0.129.8`）。
* **Calico 自身的节点 IP**：通过 `calicoctl get node <nodename> -o yaml` 查看 `spec.bgp.ipv4Address`（由 `IP_AUTODETECTION_METHOD` 或 `calico/node` 的 `IP` 参数选定），用于跨节点 BGP next-hop 或隧道外层地址。如果该 IP 也在 `192.168.0.134` 这块非 bond 网卡上，那么这块网卡故障会直接中断 Calico 跨节点网络，与 Spiderpool 无关。高可用场景下应将 Calico 的 `IP_AUTODETECTION_METHOD` 配置为选择 bond 网卡或其子网（例如 `interface=bond0`、`cidr=10.0.129.0/24`，或者在节点 `InternalIP` 位于 `bond0` 上使用 `kubernetes-internal-ip`），并重启/确认 `calico-node` 收敛正常。注意：`IP_AUTODETECTION_METHOD` 控制的是 Calico 节点 IP，不改变 `cali...` 路由的 `src` 提示，也不改变主机 MASQUERADE 的源地址选择。
* **Spiderpool 的 Underlay 母接口（master）**：`SpiderMultusConfig spec.macvlan.master`（或 NAD 的 `master`）。如果 macvlan 的母接口本身就是这块非 bond 网卡，那么依赖该母接口转发的 Pod underlay 流量必然随其物理故障而中断。对需要网卡冗余的业务，应使用 bond 网卡作为 master（预先创建好的 bond 接口，或通过 `ifacer` 配置多个 `master` 自动创建 bond）。

### 使用 `FelixConfiguration` 的 `deviceRouteSourceAddress`

将 Calico 的 `FelixConfiguration.spec.deviceRouteSourceAddress` 设置为 bond 网卡的 IP，与 Spiderpool Coordinator **兼容，但前提是理解它的作用范围并按节点配置**。它设置的是路由源地址提示，而不是通用的 SNAT 源地址配置。

`deviceRouteSourceAddress` 能做到的事：

* 为 Felix 路由表写入 main 表的设备路由设置 `src` 属性（例如本地工作负载路由 `dev cali...` 以及由 Felix 配置的 VXLAN 路由）。它不会为 BIRD 配置的 BGP 路由（`proto bird`）设置 `src`。
* 使 `ip route show` 和 `ip route get` 显示该 IP 为 `src`，并使未显式指定源地址的主机本地发出报文使用该 IP（前提是未被 MASQUERADE 规则命中并覆盖源地址）。
* 因为 Coordinator 是通过主机上的 `RouteGet(podIP).Src` 推导出 `v4HijackRouteGw`，当本地 `cali...` 路由的 `deviceRouteSourceAddress` 设为 `<bond0 IP>` 后，Coordinator 在为**之后新建或重启的 Pod** 计算网关时会选中 `<bond0 IP>` 作为 `v4HijackRouteGw`。这些新 Pod 中的 `via <gw>` hijack 路由和 `/32` 网关路由会引用 `<bond0 IP>` 而不再引用 `192.168.0.134`（同样通过静态邻居表项映射到主机侧 veth 的 MAC）。

`deviceRouteSourceAddress` **不能**做到的事：

* 不会改写未做 SNAT 的已转发 Pod 报文的源 IP。
* 不会改变 iptables/nftables `MASQUERADE` 选择的源地址。如果 `192.168.0.134` 来自主机的 SNAT，而不仅仅是主机路由查询或 Pod 的 `via` 路由，仅靠 `deviceRouteSourceAddress` 无法阻止 MASQUERADE 继续使用它。
* 不会更新已经存在于存量 Pod 中的 `via` 路由；需要重启或重建 Pod，新的网关选择才会生效。
* 只作用于 IPv4（`deviceRouteSourceAddress`）。IPv6 需要单独配置 `deviceRouteSourceAddressIPv6`。

重要约束与注意事项：

**1. 该 IP 必须在每个节点本地存在，因此必须使用按节点配置。**

Linux 内核要求路由的首选源地址是节点本地的地址（local 路由表中的 `RTN_LOCAL`）。如果把某一个节点特有的 bond0 IP（例如 `10.0.129.8`）写入全局默认 `FelixConfiguration`（名为 `default`），那些并不拥有 `10.0.129.8` 的节点将无法下发带该 `src` 的 Felix 设备路由。正确做法是按节点各创建一个名为 `node.<nodename>` 的 `FelixConfiguration`（其中 `<nodename>` 是 Calico 节点名，默认与 Kubernetes 节点名相同）。

对于使用 `kubectl apply` 应用的标准 Calico CRD（`crd.projectcalico.org/v1`）：

    apiVersion: crd.projectcalico.org/v1
    kind: FelixConfiguration
    metadata:
      # 每个节点创建一个，名称为 "node.<该节点名称>"。
      name: node.<NODE_NAME>
    spec:
      # 必须是本节点上已配置的 IPv4 地址（例如 10.0.129.8）。
      deviceRouteSourceAddress: "<BOND0_IPV4>"

如果改用 `calicoctl apply -f` 应用配置（而不是 `kubectl apply`），请将 `apiVersion` 写为 `projectcalico.org/v3`。

**2. 如果被固定的 IP 本身消失，依赖它的路由查询会停止解析。**

对于未固定 `src` 的路由，当某个地址从主机删除后，内核会重新选择源地址；而如果从主机上删除了 `deviceRouteSourceAddress` 配置的 IP，内核会将引用它作为首选源地址的路由标记失效或移除，这些路由查询会返回 `Network is unreachable`，直到该 IP 和路由恢复。Bond 可以保证成员网卡故障时 `bond0` 及其 IP 仍然在线，但不能防止 `bond0` 整体被删除或手工删除 IP 的情况。

**3. 数据平面范围。**

上述行为针对标准 Linux 路由数据平面（iptables/nftables）。Calico 的 eBPF 数据平面（`bpfEnabled: true`）和基于 IPVS 的 Service 负载均衡在路由与 NAT 处理上有所不同；在这些数据平面上请用 `conntrack` 和 `tcpdump` 验证实际报文源地址，不要默认所有 SNAT 路径都受该提示约束。

Spiderpool 目前不提供让 Coordinator 自动优先选择 bond/高可用网卡 IP 作为 `v4HijackRouteGw` 或主机 SNAT 源地址的配置项。建议组合使用上述 Calico Felix 按节点路由提示、Calico `IP_AUTODETECTION_METHOD`、bond 母接口以及 kube-proxy/Calico NAT 策略，让流量优先运行在 bond 网卡上。

### 验证清单

不要只在节点上用 `ip r get` 下结论。应同时检查 Pod 内部、已安装的路由表项以及真实报文/conntrack 状态：

**1. 在节点上对比已安装的路由表项与实时路由查询结果。**

    ip -4 -br addr
    ip link
    ip route show table main
    ip route get <target-ip>
    # 指定源 IP 查询（源 IP 必须是本节点已配置的本地 IP）：
    ip route get <target-ip> from <local-source-ip>

如果 `ip route get` 显示 `src 192.168.0.134`，而 `ip route show table main` 中匹配的路由并没有 `src` 字段，说明 `192.168.0.134` 只是内核运行时选择的源地址，而不是固定在路由表项上的属性。

**2. 检查 Pod 内部的路由、策略规则与静态邻居表项。**

    kubectl exec <pod> -- ip route get <service-clusterip>
    kubectl exec <pod> -- ip route get <calico-pod-ip>
    kubectl exec <pod> -- ip route
    kubectl exec <pod> -- ip rule
    kubectl exec <pod> -- ip neigh
    kubectl exec <pod> -- ip route show table 100

在 IPv4 hijack 路由上确认 `src` 是 Pod `eth0` 的 IP。确认 `via <gw>` 有对应的 `PERMANENT` 静态邻居表项，指向主机侧 veth 的 MAC 地址（可在节点上通过 `ip link show <host-veth>` 核对该 MAC）。如果在配置 `deviceRouteSourceAddress` 之后，Pod 内的 hijack 网关仍是 `192.168.0.134`，请重启该 Pod，让 CNI ADD 重新计算 `v4HijackRouteGw`。

**3. 确认节点上真实的 NAT 后源地址。**

从业务 Pod 向 ClusterIP 以及本地/跨节点 Calico Pod IP 持续发送测试流量，同时在源节点执行：

    conntrack -L | grep <backend-pod-ip>
    tcpdump -ni <egress-interface> host <backend-pod-ip>

* 在 `conntrack -L` 输出中，对比原始方向五元组 `src=A dst=B` 和 reply 方向五元组。reply 五元组里的目的 IP 就是经过 SNAT 后的源地址（如果没有 SNAT，它就是 `A` 本身）。
* 在出接口上抓包可以看到主机 NAT 处理后真正发往目的端的源 IP。用 `ip route get <backend-pod-ip>` 确认出接口（本机后端通常是 `cali...`，跨节点后端可能是 `bond0` 或 `vxlan.calico`/`tunl0` 等隧道接口）。
* 检查当前 kube-proxy/Calico 模式下相关的 NAT 规则，例如 `iptables-save -t nat | grep -E 'MASQUERADE|SNAT'`（如果环境使用原生 nftables 规则，同时用 `nft` 命令检查）。

**4. 分别验证存量连接和新建连接的故障切换表现。**

保持长连接（例如持续 HTTP 流或长 ping 会话）的同时，周期性地发起新建连接，然后模拟独立网卡故障。先测试 `ip link set dev <nic> down`（仅链路 down，IP 仍保留），再测试生产环境网络管理组件在链路断开时是否会清理该 IP 地址的行为。分别确认新连接能否恢复，以及存量 conntrack 是否仍引用已删除的源 IP。

如果某类特定流量确实需要严格固定主机 SNAT 的源 IP，可以在操作系统层面由管理员配置显式的 `SNAT --to-source <bond0 IP>` NAT 规则（必须排在可能命中同一批 `NEW` 连接的 MASQUERADE 规则之前生效，因为首个匹配的 NAT 规则决定映射结果），并做好重启持久化，用 `conntrack`/`tcpdump` 验证。Spiderpool 不管理这类自定义 NAT 规则；相比定制 NAT 规则，将 Calico 网络和 Spiderpool 的 Underlay 母接口都部署在 bond 网卡上通常更简单、更可靠。

## 结论

下面总结 Calico、Macvlan、Calico+Macvlan 多网卡 Pod 的连通性验证和排障结论。

| 场景 | 结果 | 不通时的丢包点 | 规避方式或前置条件 |
|-|-|-|-|
| Calico Pod 访问 Calico Pod IP | ✅ 通 | N/A | 无需额外配置。 |
| Macvlan Pod 访问同子网 Macvlan Pod IP | ✅ 通 | N/A | 使用 Macvlan 直接转发。 |
| 本地节点访问 Macvlan Pod IP，或 Macvlan Pod 访问本地节点 | ✅ 通 | N/A | 依赖 Spiderpool 在 Pod 和本地节点之间调谐 veth 路由。 |
| Macvlan Pod 访问 Calico Pod IP | ✅ 受影响集群应用 kube-proxy 规避配置后可通 | kube-proxy 可能安装 `KUBE-FORWARD` `ctstate INVALID -j DROP`，并在 TCP 路径不一致时丢包。 | 在每个节点设置 `net.netfilter.nf_conntrack_tcp_be_liberal=1` 并重启 kube-proxy。Kubernetes v1.29 或更高版本在该 sysctl 开启后，kube-proxy 才会跳过安装 INVALID drop 规则。 |
| Macvlan Pod 访问 Calico Pod 的 Service | ✅ 受影响集群应用 kube-proxy 规避配置后可通 | 同样可能受 kube-proxy INVALID drop 问题影响。 | 使用相同的 kube-proxy 规避配置。 |
| Calico Pod 访问 Macvlan Pod IP | ⚠️ 与拓扑相关 | 在 kind 中，跨节点 Pod IP 直连可能因为请求和回复路径不对称而超时。 | Calico 到 underlay 的访问优先使用 Service，或针对实际节点和 Underlay 路由拓扑单独验证。 |
| Calico Pod 访问 Macvlan Pod 的 Service | ⚠️ 单 underlay 后端与拓扑相关 | 在 kind 中，跨节点访问单 underlay 后端的 Service 流量可能被 SNAT 成每节点复用的 veth peer 地址，并在后端节点上被 reset。 | 在归因到路由调谐前，需要验证具体 Service 路径。 |
| Calico+Macvlan 多网卡 Pod 访问 Calico Pod IP | ✅ 通 | N/A | 使用 Calico 网卡和 Calico 路由。 |
| Calico+Macvlan 多网卡 Pod 访问 Macvlan Pod IP | ✅ 通 | N/A | 使用 Macvlan 网卡和 Macvlan 直连子网路由。 |
| Macvlan Pod 访问 Calico+Macvlan 多网卡 Pod 的 Macvlan IP | ✅ 通 | N/A | 当客户端与多网卡 Pod 在同一 Macvlan 子网时，优先使用该路径。 |
| Macvlan Pod 访问 Calico+Macvlan 多网卡 Pod 的 Service | ✅ 通 | N/A | 当客户端不应该依赖某个 Pod 网卡 IP 时，优先使用 Service。 |
| Macvlan Pod 访问同 Macvlan 子网内 Calico+Macvlan 多网卡 Pod 的 Calico IP | ⚠️ 可能不通 | ACK/HTTP 报文通过 Calico tunnel 回到多网卡 Pod 所在节点后，可能被 Calico workload endpoint 规则按 `ctstate INVALID` 丢弃，无法送达 Pod。 | 优先访问多网卡 Pod 的 Macvlan IP 或 Service。如果必须直连 Calico IP，可在评估集群级影响后设置 Calico Felix `disableConntrackInvalidCheck: true`。 |
| 节点或同 Underlay 网络的外部客户端访问 Calico+Macvlan Pod 的 NodePort | ✅ 通，前提是路由已调谐 | 如果没有策略路由调谐，回包可能从错误的 Pod 网卡发出。 | 依赖 Spiderpool 为 NodePort 回包流量调谐策略路由。 |
| 节点或同 Underlay 网络的外部客户端访问单 Macvlan Pod 的 NodePort | ⚠️ 与拓扑相关 | 结果取决于接收 NodePort 流量的节点以及后端 Pod 所在节点。 | 在归因到路由调谐前，需要验证具体节点和后端位置。 |

下面是 underlay 策略路由表不再复制同步的 Kubernetes 或 hijack 路由后的验证结果：

| 测试项 | 结果 | 说明 |
|-|-|-|
| 单 underlay Pod 路由状态 | table 100 只保留 veth default 路由。单 underlay 模式不会添加 `from <underlay-ip> lookup 100` 规则。 | 这符合单 underlay 行为：是否向 table 100 复制路由与是否创建 underlay 源地址规则是两个独立问题。 |
| 单 underlay Pod 访问 Calico Pod IP 或 Calico Service | ✅ 通 | 已在应用 kube-proxy INVALID 规避配置后的同节点源 Pod 上验证。 |
| Calico 或 Calico+Macvlan Pod 访问单 underlay Pod IP | ⚠️ 与拓扑相关 | 同节点访问可通；在 kind 拓扑中跨节点 Pod IP 直连超时。建议优先使用 Service。 |
| Calico 或 Calico+Macvlan Pod 访问单 underlay Pod Service | ⚠️ 与拓扑相关 | 抓包显示请求被 SNAT 成每节点复用的 veth peer 地址，后端节点 reset 了 SYN-ACK 路径。 |
| 节点或外部 underlay 客户端访问单 underlay Pod NodePort | ⚠️ 与拓扑相关 | 结果取决于接收 NodePort 的节点和后端位置。没有完整验证报文路径前，不应把已观察到的现象归因于路由调谐。 |
| Calico+Macvlan Pod 路由状态 | table 100 只保留 net1 default 和直连子网路由。main 表仍保留 underlay 直连子网路由。 | 带网关的自定义路由不会被“直连路由保留”逻辑留在 main 表。 |
| Macvlan Pod 访问 Calico+Macvlan Pod 的 Macvlan IP 或 Service | ✅ 通 | 已验证 Calico+Macvlan Pod 的 underlay 网卡在 `172.100.0.0/16`。 |
| Macvlan Pod 访问同 Macvlan 子网内 Calico+Macvlan Pod 的 Calico IP | ⚠️ 可能不通 | 该失败由 Calico workload endpoint 的 `ctstate INVALID` 处理导致。 |

说明：

* ✅: 经验证或配合文档中的 Spiderpool 路由调谐后预期可以正常通信。
* ⚠️: 需要满足额外条件或增加配置后才能稳定通信。
* kube-proxy INVALID drop 规避配置和 Calico `disableConntrackInvalidCheck: true` 解决的是不同丢包点。前者移除 kube-proxy 的 `KUBE-FORWARD` INVALID drop 规则；后者移除 Calico workload endpoint 的 INVALID drop 规则。
* underlay 策略路由表不会接收同步的 Kubernetes 或 hijack 路由。在单 underlay 模式下，已测试的 Pod IP 和 Service 路径没有观察到由该路由表行为单独导致的连通性差异；在归因 Service 或 NodePort 失败前，需要先完整验证报文路径。
