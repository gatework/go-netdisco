# Netdisco 2.117002 operation matrix

The [independent operation manifest](../testdata/upstream/operations-2.117002.json) defines 79 method and path pairs. The tables map each pair to its public entry points. Roles reflect the [pinned handlers](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/API) under normal authentication. Server policy can further restrict access.

Every network call takes a context. Object paths use an unscoped `netip.Addr`, a `PortRef` for both port path components, or an integer VLAN in 0..4095. Scoped collections and singular objects are validated before returning any result. The inputs column lists additional query keys or the JSON body. Results omit the final Go error. Methods returning only an error show the required response acknowledgement instead.

Only the explicitly listed mutations have business side effects. All tenant-prefixed requests with JSON bodies are disabled by default. See [write safeguards](upstream-contract.md) before enabling them. The action role for job submission is `api_admin` for ordinary jobs or `port_control` with applicable scope checks for custom field actions. Import access uses the configured `defanged_api_admin` role. Deletion counts exclude skiplist changes.

## General (3)

| HTTP operation | Go call | Inputs | Result or acknowledgement | Role | Behavior |
| --- | --- | --- | --- | --- | --- |
| `GET /api/v1/statistics` | `Client.Statistics` | — | `Statistics` | `api` | Latest row or 404 |
| `POST /login` | `Auth.Login` | `LoginOptions` | `Token` | `Basic` | Exchanges credentials and rotates local session |
| `GET /logout` | `Auth.Logout` | — | `{}` | `session` | Ends local session after acknowledgement |

## Objects (31)

| HTTP operation | Go call | Inputs | Result or acknowledgement | Role | Behavior |
| --- | --- | --- | --- | --- | --- |
| `GET /api/v1/object/device/{ip}` | `Devices.Get` | — | `Device` | `api` | Singular object |
| `PUT /api/v1/object/device/{ip}/arps` | `Devices.ImportARPs` | `[]ARPImport` | `{}` | `defanged_api_admin` | ARP import with unscoped `netip.Addr` and a 48-bit MAC |
| `GET /api/v1/object/device/{ip}/device_ips` | `Devices.IPs` | — | `[]DeviceIP` | `api` | List may be empty |
| `DELETE /api/v1/object/device/{ip}/jobs` | `Devices.DeleteJobs` / `Devices.ClearJobs` | `port, action, status, username, userip, backend` | `int64` | `api_admin` | Deletes device jobs and skiplist records |
| `GET /api/v1/object/device/{ip}/modules` | `Devices.Modules` | — | `[]DeviceModule` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/neighbors` | `Devices.Neighbors` | `scope, hops, vlan` | `NeighborMap` | `api` | Graph can have unmatched endpoints |
| `GET /api/v1/object/device/{ip}/nodes` | `Nodes.OnDevice` | `active_only, include, port_context` | `[]Node` | `api` | List may be empty |
| `PUT /api/v1/object/device/{ip}/nodes` | `Devices.ImportNodes` | `[]NodeImport` | `{}` | `defanged_api_admin` | Requests macsuck import |
| `GET /api/v1/object/device/{ip}/port/{port}` | `Ports.Get` | — | `DevicePort` | `api` | Singular object |
| `GET /api/v1/object/device/{ip}/port/{port}/active_nodes` | `Ports.ActiveNodes` | — | `[]Node` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/active_nodes_with_age` | `Ports.ActiveNodesWithAge` | — | `[]NodeWithAge` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/agg_master` | `Ports.AggregateMaster` | — | `DevicePort` | `api` | Master has its own port identity |
| `GET /api/v1/object/device/{ip}/port/{port}/last_node` | `Ports.LastNode` | — | `LastNode` | `api` | Singular object |
| `GET /api/v1/object/device/{ip}/port/{port}/logs` | `Ports.Logs` | — | `[]DevicePortLog` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/neighbor` | `Ports.Neighbor` | — | `Device` | `api` | Neighbor has its own device IP |
| `GET /api/v1/object/device/{ip}/port/{port}/nodes` | `Ports.Nodes` | — | `[]Node` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/nodes_with_age` | `Ports.NodesWithAge` | — | `[]NodeWithAge` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/port_vlans` | `Ports.PortVLANs` | — | `[]DevicePortVLAN` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/power` | `Ports.Power` | — | `DevicePortPower` | `api` | Singular object |
| `GET /api/v1/object/device/{ip}/port/{port}/properties` | `Ports.Properties` | — | `DevicePortProperties` | `api` | Singular object |
| `GET /api/v1/object/device/{ip}/port/{port}/ssid` | `Ports.SSIDs` | — | `[]DevicePortSSID` | `api` | Multiple SSIDs on one radio |
| `GET /api/v1/object/device/{ip}/port/{port}/vlans` | `Ports.VLANs` | — | `[]DeviceVLAN` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/port/{port}/wireless` | `Ports.Wireless` | — | `DevicePortWireless` | `api` | Singular object |
| `GET /api/v1/object/device/{ip}/port_vlans` | `Devices.PortVLANs` | — | `[]DevicePortVLAN` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/ports` | `Devices.Ports` | — | `[]DevicePort` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/power_modules` | `Devices.PowerModules` | — | `[]DevicePowerModule` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/powered_ports` | `Devices.PoweredPorts` | — | `[]DevicePortPower` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/ssids` | `Devices.SSIDs` | — | `[]DevicePortSSID` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/vlans` | `Devices.VLANs` | — | `[]DeviceVLAN` | `api` | List may be empty |
| `GET /api/v1/object/device/{ip}/wireless_ports` | `Devices.WirelessPorts` | — | `[]DevicePortWireless` | `api` | List may be empty |
| `GET /api/v1/object/vlan/{vlan}/nodes` | `Nodes.InVLAN` | `active_only, include` | `[]Node` | `api` | List may be empty |

## Search (4)

| HTTP operation | Go call | Inputs | Result or acknowledgement | Role | Behavior |
| --- | --- | --- | --- | --- | --- |
| `GET /api/v1/search/device` | `Devices.Search` / `Devices.All` | `q, name, location, dns, ip, description, mac, model, os, os_ver, vendor, layers, matchall, fields, seeallcolumns, limit, offset` | `[]DeviceSearchResult` | `api` | Only paged search, IP included in projection |
| `GET /api/v1/search/node` | `Nodes.Search`, `Nodes.BindingsByIP`, `Nodes.SightingsByMAC` | `q, partial, deviceports, port_context, show_vendor, archived, daterange, age_invert` | `NodeSearchResult`, `[]NodeIPSearchResult`, `[]NodeSighting` | `api` | Empty array or MAC or address result |
| `GET /api/v1/search/port` | `Ports.Search` | `q, partial, uplink, descr, ethernet` | `[]PortSearchResult` | `api` | Text, MAC or VLAN join |
| `GET /api/v1/search/vlan` | `VLANs.Search` | `q` | `[]VLANSearchResult` | `api` | Carrying devices with VLAN join |

## Reports (34)

| HTTP operation | Go call | Inputs | Result or acknowledgement | Role | Behavior |
| --- | --- | --- | --- | --- | --- |
| `GET /api/v1/report/device/deviceaddrnodns` | `Reports.DeviceAddressesWithoutDNS` | — | `[]DeviceAddressWithoutDNSRow` | `api` | Read report rows |
| `GET /api/v1/report/device/devicebylocation` | `Reports.DevicesByLocation` | — | `[]DeviceLocationRow` | `api` | Read report rows |
| `GET /api/v1/report/device/devicednsmismatch` | `Reports.DeviceDNSMismatches` | — | `[]DeviceDNSMismatchRow` | `api` | Read report rows |
| `GET /api/v1/report/device/deviceinventory` | `Reports.DeviceInventory` | — | `[]DeviceInventoryRow` | `api` | Read report rows |
| `GET /api/v1/report/device/devicemultipleaddresses` | `Reports.DevicesWithMultipleAddresses` | — | `[]DeviceMultipleAddressesRow` | `api` | Read report rows |
| `GET /api/v1/report/device/devicepoestatus` | `Reports.DevicePoEStatus` | — | `[]DevicePoEStatusRow` | `api` | Module power with device inventory |
| `GET /api/v1/report/device/devicesharedaddresses` | `Reports.SharedDeviceAddresses` | — | `[]SharedDeviceAddressRow` | `api` | Read report rows |
| `GET /api/v1/report/device/devicesmissingmodeloros` | `Reports.DevicesMissingModelOrOS` | — | `[]DeviceInventoryRow` | `api` | Read report rows |
| `GET /api/v1/report/device/portutilization` | `Reports.PortUtilization` | `age_num, age_unit` | `[]PortUtilizationRow` | `api` | Read report rows |
| `GET /api/v1/report/device/recentlyaddeddevices` | `Reports.RecentlyAddedDevices` | `since` | `[]RecentlyAddedDeviceRow` | `api` | Read report rows |
| `GET /api/v1/report/ip/duplicateprivatenetworks` | `Reports.DuplicatePrivateNetworks` | — | `[]DuplicatePrivateNetworkRow` | `api` | Read report rows |
| `GET /api/v1/report/ip/ipinventory` | `Reports.IPInventory` | `subnet, daterange, age_invert, limit, never` | `[]IPInventoryRow` | `api` | 256 default, 8192 cap, Never needs IPv4 |
| `GET /api/v1/report/ip/subnets` | `Reports.SubnetUtilization` | `subnet, daterange, age_invert` | `[]SubnetUtilizationRow` | `api` | age_invert ignored upstream |
| `GET /api/v1/report/node/nodemultiips` | `Reports.NodesWithMultipleIPs` | — | `[]NodeMultipleIPsRow` | `api` | Read report rows |
| `GET /api/v1/report/node/nodesdiscovered` | `Reports.DiscoveredNodes` | `remote_id, remote_type, aps, phones, matchall` | `[]DiscoveredNodeRow` | `api` | Read report rows |
| `GET /api/v1/report/port/duplexmismatch` | `Reports.DuplexMismatches` | — | `[]DuplexMismatchRow` | `api` | Read report rows |
| `GET /api/v1/report/port/halfduplex` | `Reports.HalfDuplexPorts` | — | `[]HalfDuplexPortRow` | `api` | Read report rows |
| `GET /api/v1/report/port/portadmindown` | `Reports.AdministrativelyDownPorts` | — | `[]AdministrativelyDownPortRow` | `api` | Read report rows |
| `GET /api/v1/report/port/portblocking` | `Reports.BlockingPorts` | — | `[]BlockingPortRow` | `api` | Read report rows |
| `GET /api/v1/report/port/portmultinodes` | `Reports.PortsWithMultipleNodes` | `vlan` | `[]PortMultipleNodesRow` | `api` | Read report rows |
| `GET /api/v1/report/port/portserrordisabled` | `Reports.ErrorDisabledPorts` | — | `[]ErrorDisabledPortRow` | `api` | Read report rows |
| `GET /api/v1/report/port/portssid` | `Reports.SSIDSummary` / `Reports.SSIDPorts` | `ssid` | `[]SSIDSummaryRow` / `[]SSIDPortRow` | `api` | Omitted vs present ssid selects result |
| `GET /api/v1/report/port/portswithmostvlans` | `Reports.PortsWithMostVLANs` | `threshold` | `[]PortVLANCountRow` | `api` | Read report rows |
| `GET /api/v1/report/port/portvlanmismatch` | `Reports.VLANMismatches` | — | `[]VLANMismatchRow` | `api` | Preserves text and array columns |
| `GET /api/v1/report/vlan/devicevlancount` | `Reports.DeviceVLANCount` | — | `[]DeviceVLANCountRow` | `api` | Read report rows |
| `GET /api/v1/report/vlan/vlaninventory` | `Reports.VLANInventory` | — | `[]VLANInventoryRow` | `api` | Only devices with port membership |
| `GET /api/v1/report/vlan/vlanmultiplenames` | `Reports.VLANMultipleNames` | — | `[]VLANMultipleNamesRow` | `api` | Read report rows |
| `GET /api/v1/report/vlan/vlansneverconfigured` | `Reports.VLANsNeverConfigured` | `chunk_size` | `[]DeviceVLANListRow` | `api` | Grouping within rows |
| `GET /api/v1/report/vlan/vlansonlyuplinks` | `Reports.VLANsOnlyOnUplinks` | `chunk_size` | `[]DeviceVLANListRow` | `api` | Grouping within rows |
| `GET /api/v1/report/vlan/vlansunused` | `Reports.UnusedVLANs` | `chunk_size, since` | `[]DeviceVLANListRow` | `api` | Grouping within rows |
| `GET /api/v1/report/wireless/apchanneldist` | `Reports.APChannelDistribution` | — | `[]APChannelDistributionRow` | `api` | Read report rows |
| `GET /api/v1/report/wireless/apclients` | `Reports.APClients` | — | `[]APClientsRow` | `api` | Joined ports is a single object |
| `GET /api/v1/report/wireless/apradiochannelpower` | `Reports.APRadioChannelPower` | — | `[]APRadioChannelPowerRow` | `api` | Read report rows |
| `GET /api/v1/report/wireless/ssidinventory` | `Reports.SSIDInventory` | — | `[]SSIDSummaryRow` | `api` | Read report rows |

## Queue (5)

| HTTP operation | Go call | Inputs | Result or acknowledgement | Role | Behavior |
| --- | --- | --- | --- | --- | --- |
| `GET /api/v1/queue/backends` | `Queue.Backends` | — | `[]string` | `api_admin` | Distinct skiplist backend names |
| `DELETE /api/v1/queue/jobs` | `Queue.Delete` / `Queue.Clear` | `device, port, action, status, username, userip, backend` | `int64` | `api_admin` | Deletes jobs and skiplist records |
| `GET /api/v1/queue/jobs` | `Queue.Jobs` | `limit, device, port, action, status, username, userip, backend` | `[]Job` | `api_admin` | Newest first, no offset |
| `POST /api/v1/queue/jobs` | `Queue.Submit` | `[]JobSpec` | `success` | `action role` | Enqueues work or changes custom fields inline |
| `GET /api/v1/queue/status` | `Queue.Status` | `since` | `QueueStatus` | `api_admin` | Counts with optional m/h/d window |

## User (2)

| HTTP operation | Go call | Inputs | Result or acknowledgement | Role | Behavior |
| --- | --- | --- | --- | --- | --- |
| `POST /api/v1/user` | `Users.IssueToken` / `Users.RevokeToken` | `TokenRequest` / `username + revoke` | `Token` / `revoked` | `api_admin` | Creates or updates a default-database identity |
| `GET /api/v1/users` | `Users.List` | — | `[]User` | `api_admin` | Tenant users with token hints |

## Extensions

`Reports.List(ctx)` reads `GET /swagger.json` under the configured prefix and tenant. It selects GET reports, rejects unsafe segments and sorts by category and tag. Discovery does not confer access.

`Reports.Run[T](ctx, ref, params)` reads `GET /api/v1/report/{category}/{tag}` using caller-defined columns and repeated query values. These extensions add no entries to the pinned manifest. Both share the normal read deadline, response bound and authentication policy.
