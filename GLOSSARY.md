# Domain glossary

| Term | Meaning in this client |
| --- | --- |
| Device | An inventory record identified by its canonical IP. Interface addresses are Device IP records. |
| Port | A physical or logical interface identified by device IP and the server's port name. Port names may contain slashes. |
| PortRef | Immutable combination of an unscoped device address and the original port name. Names are case-sensitive and unescaped. |
| EndpointPosition | A MAC at a switch, exact port and numeric VLAN. A unique position refers only to the authorized evidence and time policy. |
| LinkAssessment | Four independent classifications for admin, operational, spanning tree and error-disable evidence. |
| PortState | Link fields, optional ifIndex and device discovery timestamp from three scoped reads. |
| NodeEvidence | Independent ordered bindings and sightings for a canonical MAC. Rows can span VRFs and times. |
| Shared failure | A device-wide batch error that invalidates all observations for one device. |
| Node search result | Empty array, collections for a MAC, or IP and NetBIOS matches for an address or name. |
| Node | A learned endpoint MAC and its sightings, not another name for a managed device. |
| IP binding | A recorded association between an IP and MAC. A nil VRF is unknown, while an empty VRF is the default routing table. |
| DateRange | Two ordered, inclusive calendar dates with no time zone conversion. |
| Sighting | A node observed on a device port at recorded times; active and historical sightings differ. |
| Port observation | Separate scoped reads of a port, related records and active-only sightings. No discovery job is sent. |
| Port observation batch | Ordered results for up to 64 port references. Repeated ports and per-device evidence share reads for this call only. |
| Activity | The active flag on one sighting or address binding. A missing flag is unknown. Recency must be evaluated separately. |
| VLAN | A numeric broadcast-domain identifier. VLAN membership, native PVID and textual port VLAN labels remain separate. |
| Tenant | A selected inventory database. Authentication and token issuance use the default authentication database. |
| Report | A server-enabled tabular query, identified by category and tag. Custom report columns belong to the installation. |
| Job | A queue record for backend work. Submission and completion are different events. |
| Skiplist | Backend deferral records keyed by backend and device. An action matches membership in the record’s action set. Deletion removes the whole record. |
| Job selection | Listing supports a limit. Deletion has no limit and can also remove skiplist records. |
| Unconfirmed write | A dispatched change whose outcome cannot be established from the response. Reconcile state before retrying. |
| Import | A node/MAC or ARP/neighbor batch submitted to a worker route. HTTP success does not prove processing. |
| Token | An API credential issued or renewed by the authentication database. Permanent status is a server grant. |
| Token ACL | A source-address Host Group ACL on a token, not a route permission list. |
| Session | Cookie-backed authentication state used by logout and tenant forwarding. It is separate from a token. |
| Neighbor map | Upstream topology nodes and links. Filtering may retain links whose endpoint nodes are absent. |
| Projection | Explicit device columns selected for search. An unselected nullable field remains nil. |
