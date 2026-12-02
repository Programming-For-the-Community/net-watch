package model

// ============================================================================
// Implementation order: 9 of 10
// Depends on: model.SystemRole (#5)
// Unblocks:   createDevice / updateDevice mutations, LAN discovery "adopt"
// ============================================================================
//
// DeviceSpec is the user-editable part of a device (DB/tables/030_devices.sql).
// Normalize cleans up input from the UI, the assistant and LAN discovery.
// Validate catches what the DB can't, such as an address that is really a URL.
//
// Suggested API (model/device.go):
//
//	type DeviceSpec struct {
//		NetworkID  *int64      // nil = global, checked on every network
//		Kind       string      // device_kinds.code, default "other"
//		Name       string
//		Address    string      // IP address or hostname
//		MACAddress string      // optional
//		SystemRole *SystemRole // optional
//		Notes      string
//	}
//
//	func (d DeviceSpec) Normalize() DeviceSpec
//	func (d DeviceSpec) Validate() error

// ----------- Normalize -----------
// [ ] TestNormalize_TrimsNameAddressAndNotes
// [ ] TestNormalize_LowercasesHostname
// [ ] TestNormalize_StripsBracketsFromIPv6
//       "[fe80::1]" → "fe80::1"
// [ ] TestNormalize_CanonicalisesMAC
//       "AA-BB-CC-DD-EE-FF", "aabb.ccdd.eeff" → "aa:bb:cc:dd:ee:ff"
// [ ] TestNormalize_EmptyKindBecomesOther
// [ ] TestNormalize_IsIdempotent
//       Normalize(Normalize(d)) == Normalize(d)
// [ ] TestNormalize_LeavesInvalidValuesForValidateToReport
//       Normalize never fails; a bad MAC is passed through unchanged

// ----------- Validate: name and address -----------
// [ ] TestValidate_BlankNameReturnsError
// [ ] TestValidate_BlankAddressReturnsError
// [ ] TestValidate_AcceptsIPv4IPv6AndHostnames
//       "192.168.1.10", "fe80::1", "nas", "nas.local", "pi-4.home.arpa"
// [ ] TestValidate_URLAddressReturnsErrAddressIsURL
//       "http://nas.local". Common from users and the assistant; the
//       error should say to put the scheme in the HTTP check config instead
// DECIDE: is "nas.local:8080" allowed? Recommended: no. Ports belong to a
// check (TCP/HTTP config), not the device.
// [ ] TestValidate_AddressWithPortReturnsError
// [ ] TestValidate_InvalidHostnameReturnsError
//       spaces, label > 63 chars, leading/trailing hyphen, total > 253 chars
// DECIDE: allow IPv6 zones ("fe80::1%eth0")? Recommended: yes. Link-local
// addresses are common on home networks and are useless without a zone.
// [ ] TestValidate_IPv6WithZoneIsAccepted

// ----------- Validate: MAC -----------
// [ ] TestValidate_EmptyMACIsAccepted
// [ ] TestValidate_InvalidMACReturnsError
// [ ] TestValidate_NonEthernetLengthMACReturnsError
//       net.ParseMAC accepts 8- and 20-byte forms; macaddr only takes 6

// ----------- Validate: system role -----------
// From get_network_health: the gateway belongs to one network, and the
// internet/dns baselines are global.
// [ ] TestValidate_GatewayRoleRequiresNetwork
// [ ] TestValidate_InternetAndDNSRolesMustBeGlobal
// [ ] TestValidate_InvalidRoleReturnsErrUnknownSystemRole
// [ ] TestValidate_NoRoleIsAccepted

// ----------- Combined -----------
// [ ] TestValidate_ReportsAllProblemsAtOnce
//       use the same choice as check.Spec.Validate (#8) for consistency
