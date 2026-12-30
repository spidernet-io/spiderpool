# SpiderMultusConfig

A SpiderMultusConfig resource represents a best practice to generate a multus net-attach-def CR object for spiderpool to use.

For details on using this CRD, please read the [SpiderMultusConfig guide](./../usage/spider-multus-config.md).

## Sample YAML

```yaml
apiVersion: spiderpool.spidernet.io/v2beta1
kind: SpiderMultusConfig
metadata:
  name: demo
  namespace: default
  annotations:
    multus.spidernet.io/cr-name: "macvlan-100"
    multus.spidernet.io/cni-version: 0.4.0
    cni.spidernet.io/cniconfig-name: "macvlan-100"
spec:
  cniType: macvlan
  macvlan:
    master: ["eth0"]
    vlanID: 100
    ippools:
      ipv4: ["default-pool-v4"]
      ipv6: ["default-pool-v6"]
```

## SpiderMultusConfig definition

### Metadata

| Field       | Description                                         | Schema | Validation |
|-------------|-----------------------------------------------------|--------|------------|
| name        | The name of this SpiderMultusConfig resource        | string | required   |
| namespace   | The namespace of this SpiderMultusConfig resource   | string | required   |
| annotations | The annotations of this SpiderMultusConfig resource | map    | optional   |

### Metadata.annotations

You can also set annotations for this SpiderMultusConfig resource, then the corresponding Multus net-attach-def resource will inherit these annotations too.  
And you can also use special annotation `multus.spidernet.io/cr-name` and `multus.spidernet.io/cni-version` to customize the corresponding Multus net-attach-def resource name and CNI version.

| Field                           | Description                                               | Schema | Validation | Default |
|---------------------------------|-----------------------------------------------------------|--------|------------|---------|
| multus.spidernet.io/cr-name     | The customized Multus net-attach-def resource name        | string | optional   |         |
| multus.spidernet.io/cni-version | The customized Multus net-attach-def resource CNI version | string | optional   | 0.3.1   |
| cni.spidernet.io/cniconfig-name | The customized CNI config name                            | string | optional   |         |

### Spec

This is the SpiderReservedIP spec for users to configure.

| Field             | Description                                                                                 | Schema                                                                       | Validation | Values                                        | Default |
|-------------------|---------------------------------------------------------------------------------------------|------------------------------------------------------------------------------|------------|-----------------------------------------------|---------|
| cniType           | expected main CNI type                                                                      | string                                                                       | require    | macvlan, ipvlan, vlan, eni-vlan, sriov, ovs, ib-sriov, custom |         |
| macvlan           | macvlan CNI configuration                                                                   | [SpiderMacvlanCniConfig](./crd-spidermultusconfig.md#spidermacvlancniconfig) | optional   |                                               |         |
| ipvlan            | ipvlan CNI configuration                                                                    | [SpiderIPvlanCniConfig](./crd-spidermultusconfig.md#spideripvlancniconfig)   | optional   |                                               |         |
| vlan              | vlan CNI configuration                                                                      | [SpiderVlanCniConfig](./crd-spidermultusconfig.md#spidervlancniconfig)       | optional   |                                               |         |
| enivlan           | eni-vlan CNI configuration for the IaaS sub-ENI scenario                                    | [SpiderEniVlanCniConfig](./crd-spidermultusconfig.md#spiderenivlancniconfig) | optional   |                                               |         |
| sriov             | sriov CNI configuration                                                                     | [SpiderSRIOVCniConfig](./crd-spidermultusconfig.md#spidersriovcniconfig)     | optional   |                                               |         |
| ibsriov           | infiniband ib-sriov CNI configuration                                                       | [SpiderIBSRIOVCniConfig](./crd-spidermultusconfig.md#spideribsriovcniconfig) | optional   |                                               |         |
| ipoib             | infiniband ipoib CNI configuration                                                          | [SpiderIpoibCniConfig](./crd-spidermultusconfig.md#spideripoibcniconfig)     | optional   |                                               |         |
| ovs               | ovs CNI configuration                                                                       | [SpiderOvsCniConfig](./crd-spidermultusconfig.md#spiderovscniconfig)         | optional   |                                               |         |
| enableCoordinator | enable coordinator or not                                                                   | boolean                                                                      | optional   | true,false                                    | true    |
| disableIPAM       | Deprecated: use `ipam.enabled` instead. disable IPAM. when set to be true, any configuration of CNI's ippools field will be ignored. If `ipam.enabled` is set, it takes precedence over this field | boolean                                                                      | optional   | true,false                                    | false    |
| ipam              | spiderpool IPAM plugin configuration                                                        | [SpiderIPAMConfig](./crd-spidermultusconfig.md#spideripamconfig)             | optional   |                                               |         |
| coordinator       | coordinator CNI configuration. Unset fields inherit the global default from SpiderCoordinator; set fields here override the default for this SpiderMultusConfig and its generated NetworkAttachmentDefinition, including `policyRoutes`. `hostRuleTable` only takes effect in SpiderCoordinator; setting it in SpiderMultusConfig has no effect. | [CoordinatorSpec](./crd-spidercoordinator.md#spec)                           | optional   |                                               |         |
| customCNI         | a string that represents custom CNI configuration                                           | string                                                                       | optional   |                                               |         |
| chainCNIJsonData         | a list of string that represents chain CNI configuration, such as tune plugin.                                           | []string                                                                       | optional   |                                               |         |

#### SpiderIPAMConfig

| Field      | Description                                                                                                             | Schema                                                   | Validation | Values     | Default |
|------------|-------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------|------------|------------|---------|
| enabled    | enable the spiderpool IPAM plugin in the generated network-attachment-definition. It takes precedence over the deprecated `disableIPAM` field | boolean                                                  | optional   | true,false | true    |
| logOptions | logging configuration of the spiderpool IPAM plugin                                                                     | [LogOptions](./crd-spidermultusconfig.md#logoptions)     | optional   |            |         |

#### LogOptions

| Field           | Description                                                                                                       | Schema | Validation | Values                 | Default |
|-----------------|-------------------------------------------------------------------------------------------------------------------|--------|------------|------------------------|---------|
| logLevel        | log level. unset means the plugin's own default (debug)                                                          | string | optional   | debug,info,warn,error  |         |
| logFilePath     | path of the log file. unset means the plugin's own default log file path                                          | string | optional   |                        |         |
| logFileMaxSize  | maximum size in megabytes of a log file before it gets rotated. unset means the default (100)                     | int    | optional   | >= 0                   | 100     |
| logFileMaxAge   | maximum number of days to retain old rotated log files. unset means the default (30). 0 means no day limit        | int    | optional   | >= 0                   | 30      |
| logFileMaxCount | maximum number of old rotated log files to retain. unset means the default (10). 0 means retaining all old files  | int    | optional   | >= 0                   | 10      |

#### SpiderMacvlanCniConfig

| Field   | Description                                                                                                                        | Schema                                                         | Validation | Values   |
|---------|------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|----------|
| master  | the Interfaces on your master, you could specify a single one Interface<br/> or multiple Interfaces to generate one bond Interface | list of strings                                                | required   |          |
| vlanID  | vlan ID                                                                                                                            | int                                                            | optional   | [0,4094] |
| bond    | expected bond Interface configurations                                                                                             | [BondConfig](./crd-spidermultusconfig.md#bondconfig)           | optional   |          |
| mtu     | mtu of the Interface                                                        | int                                                            | optional   | the max mtu can't be over than the max mtu of the Interface  |
| rdmaResourceName | the RDMA resource name of the nic | string | optional | |
| ippools | the default IPPools in your CNI configurations                                                                                     | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |          |

#### SpiderIPvlanCniConfig

| Field   | Description                                                                                                                        | Schema                                                         | Validation | Values   |
|---------|------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|----------|
| master  | the Interfaces on your master, you could specify a single one Interface<br/> or multiple Interfaces to generate one bond Interface | list of strings                                                | required   |          |
| vlanID  | vlan ID                                                                                                                            | int                                                            | optional   | [0,4094] |
| bond    | expected bond Interface configurations                                                                                             | [BondConfig](./crd-spidermultusconfig.md#bondconfig)           | optional   |          |
| mtu     | mtu of the Interface                                                        | int                                                            | optional   | the max mtu can't be over than the max mtu of the Interface  |
| rdmaResourceName | the RDMA resource name of the nic | string | optional | |
| ippools | the default IPPools in your CNI configurations                                                                                     | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |          |

#### SpiderVlanCniConfig

| Field   | Description                                                                                                                        | Schema                                                         | Validation | Values   |
|---------|------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|----------|
| master  | the Interfaces on your master, you could specify a single one Interface<br/> or multiple Interfaces to generate one bond Interface | list of strings                                                | required   |          |
| vlanID  | static vlan ID, fully aligned with the community vlan CNI. For IaaS dynamic VLAN allocation, use cniType `eni-vlan` instead        | int                                                            | required   | [0,4094] |
| bond    | expected bond Interface configurations                                                                                             | [BondConfig](./crd-spidermultusconfig.md#bondconfig)           | optional   |          |
| mtu     | mtu of the Interface                                                        | int                                                            | optional   | the max mtu can't be over than the max mtu of the Interface  |
| rdmaResourceName | the RDMA resource name of the nic | string | optional | |
| ippools | the default IPPools in your CNI configurations                                                                                     | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |          |

#### SpiderEniVlanCniConfig

The eni-vlan CNI only serves the IaaS sub-ENI scenario: the VLAN ID and MAC address are dynamically allocated by the IaaS provider and delivered through the spiderpool IPAM plugin, so there is no vlanID field. When `validateIaasNetConfig` is enabled, the eni-vlan plugin performs an ARP-based pre-flight validation of the cloud-assigned IP/VLAN/MAC triple with the real IP/MAC before configuring the Pod IP and fails closed on validation failure. The eni-vlan CNI strongly depends on the spiderpool IPAM plugin, so disabling IPAM is forbidden. In this mode the IPAM-stage gateway detection and IP conflict detection cannot work and must be globally disabled through the Helm values `ipam.enableGatewayDetection` and `ipam.enableIPConflictDetection`.

| Field                   | Description                                                                                         | Schema                                                         | Validation | Values   | Default |
|-------------------------|-----------------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|----------|---------|
| master                  | the parent NIC(s) on the node used to create the VLAN sub-interface                                 | list of strings                                                | required   |          |         |
| mtu                     | mtu of the Interface                                                                                | int                                                            | optional   | >= 0     | 0       |
| validateIaasNetConfig | perform the pre-flight validation of the cloud-assigned IP/VLAN/MAC triple (ARP probe with the real IP/MAC) before configuring the Pod IP | bool                        | optional   | true,false | false  |
| validationRetries       | number of ARP probe attempts before failing                                                         | int                                                            | optional   | >= 1     | 3       |
| validationTimeoutMs     | per-probe reply timeout in milliseconds                                                             | int                                                            | optional   | >= 1     | 500     |
| ippools                 | the default IPPools in your CNI configurations                                                      | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |          |         |

#### SpiderSRIOVCniConfig

| Field         | Description                                                                               | Schema                                                         | Validation |
|---------------|-------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|
| resourceName  | this property will create an annotation for Multus net-attach-def to cooperate with SRIOV | string                                                         | required   |
| vlanID        | vlan ID                                                                                   | int                                                            | optional   |
| mtu           | mtu of the vf Interface, the max mtu can't be over than the PF Interface                  | int                                                            | optional   |
| minTxRateMbps | change the allowed minimum transmit bandwidth, in Mbps, for the VF. Setting this to 0 disables rate limiting. The min_tx_rate value should be <= max_tx_rate. Support of this feature depends on NICs and drivers | int | optional |
| maxTxRateMbps | change the allowed maximum transmit bandwidth, in Mbps, for the VF. Setting this to 0 disables rate limiting | int | optional |
| rdmaIsolation    | enable RDMA CNI plugin is intended to be run as a chained CNI plugin. it ensures isolation of RDMA traffic from other workloads in the system by moving the associated RDMA interfaces of the provided network interface to the container'snetwork namespace path                                          | bool                                                           | optional   |
| ippools       | the default IPPools in your CNI configurations                                            | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |

#### SpiderIBSRIOVCniConfig

| Field                | Description                                                                                                                                                                                                                                     | Schema                                                         | Validation |
|----------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|
| resourceName         | this property will create an annotation for Multus net-attach-def to cooperate with ib-sriov                                                                                                                                                    | string                                                         | required   |
| pkey                 | InfiniBand pkey for VF, this field is used by [ib-kubernetes](https://github.com/Mellanox/ib-kubernetes) to add pkey with guid to InfiniBand subnet manager client e.g. [Mellanox UFM](https://www.nvidia.com/en-us/networking/infiniband/ufm/) | string                                                         | optional   |
| linkState            | Enforces link state for the VF. Allowed values: auto, enable [default], disable                                                                                                                                                                 | string                                                         | optional   |
| rdmaIsolation    | enable RDMA CNI plugin is intended to be run as a chained CNI plugin. it ensures isolation of RDMA traffic from other workloads in the system by moving the associated RDMA interfaces of the provided network interface to the container'snetwork namespace path                                          | bool                                                           | optional   |
| ibKubernetesEnabled  | Enforces ib-sriov-cni to work with [ib-kubernetes](https://github.com/Mellanox/ib-kubernetes) , default to false                                                                                                                                | bool                                                           | optional   |
| ippools              | the default IPPools in your CNI configurations                                                                                                                                                                                                  | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |

#### SpiderIpoibCniConfig

| Field   | Description                                   | Schema                                                         | Validation |
|---------|-----------------------------------------------|----------------------------------------------------------------|------------|
| master  | master interface name                         | string                                                         | required   |
| ippools | the default IPPools in your CNI configurations | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |

#### SpiderOvsCniConfig

| Field        | Description                                                                               | Schema                                                         | Validation |
|--------------|-------------------------------------------------------------------------------------------|----------------------------------------------------------------|------------|
| bridge       | name of the bridge to use                                                                 | string                                                         | required   |
| vlan         | vlan ID of attached port. Trunk port if not specified                                     | int                                                            | optional   |
| trunk        | List of VLAN ID's and/or ranges of accepted VLAN ID's                                     | [Trunk](./crd-spidermultusconfig.md#trunk)                     | optional   |
| deviceID     | PCI address of a VF in valid sysfs format                                                 | string                                                         | optional   |
| ippools      | the default IPPools in your CNI configurations                                            | [SpiderpoolPools](./crd-spidermultusconfig.md#spiderpoolpools) | optional   |

#### BondConfig

| Field                 | Description                            | Schema | Validation | Values |
|-----------------------|----------------------------------------|--------|------------|--------|
| Name                  | the expected bond interface name       | string | required   |        |
| Mode                  | bond interface mode                    | int    | required   | [0,6]  |
| Options               | expected bond Interface configurations | string | optional   |        |

#### Trunk

| Field                 | Description                            | Schema | Validation | Values   |
|-----------------------|----------------------------------------|--------|------------|----------|
| minID                 | the min value of vlan ID               | int    | optional   | [0,4094] |
| maxID                 | the max value of vlan ID               | int    | optional   | [0,4094] |
| id                    | the value of vlan ID                   | int    | optional   | [0,4094] |

#### SpiderpoolPools

| Field                 | Description                                            | Schema          | Validation |
|-----------------------|--------------------------------------------------------|-----------------|------------|
| ipv4                  | the default IPv4 IPPools in your CNI configurations     | list of strings | optional   |
| ipv6                  | the default IPv6 IPPools in your CNI configurations     | list of strings | optional   |
| matchMasterSubnet     | whether to match the master subnet, only for sriov-cni | bool            | optional   |
