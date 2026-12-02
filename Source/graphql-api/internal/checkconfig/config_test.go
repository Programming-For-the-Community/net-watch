package checkconfig

// ============================================================================
// Implementation order: 7 of 10
// Depends on: model.CheckType (#5)
// Unblocks:   check.Spec.Validate (#8), the poller's checkers
// ============================================================================
//
// checks.config (DB/tables/040_checks.sql) is jsonb with a different shape
// for each check type. Parse decodes it into a typed struct with defaults
// applied, so checkers never see raw JSON. The device's address is the target
// for every type (for DNS, the device is the DNS server).
//
// Suggested API (internal/checkconfig/config.go):
//
//	type Config interface{ Validate() error }
//
//	type ICMP struct {
//		Count int `json:"count"` // pings per check, default 1
//	}
//	type TCP struct {
//		Port int `json:"port"` // required
//	}
//	type HTTP struct {
//		Scheme         string `json:"scheme"`          // "http" | "https"
//		Port           int    `json:"port"`            // 0 = scheme default
//		Path           string `json:"path"`            // default "/"
//		Method         string `json:"method"`          // default "GET"
//		ExpectedStatus []int  `json:"expected_status"` // empty = any 2xx/3xx
//	}
//	type DNS struct {
//		Name       string `json:"name"`        // name to resolve, required
//		RecordType string `json:"record_type"` // default "A"
//	}
//
//	func Parse(t model.CheckType, raw json.RawMessage) (Config, error)
//	func (c TCP) Addr(address string) string
//	func (c HTTP) URL(address string) string

// ----------- Parse (shared) -----------
// [ ] TestParse_UnknownCheckTypeReturnsErrUnknownCheckType
// [ ] TestParse_EmptyObjectAppliesDefaultsForEachType
//       {} is the column default, so it must parse for ICMP (and fail
//       validation for TCP/DNS, which have required fields)
// [ ] TestParse_NilOrEmptyRawIsTreatedAsEmptyObject
// [ ] TestParse_ReturnsConcreteTypeForEachCheckType
//       Parse(CheckTCP, ...) returns a TCP, and so on
// DECIDE: reject unknown fields? Recommended: yes (DisallowUnknownFields),
// so a typo like {"prot": 22} from the assistant fails loudly instead of
// silently defaulting.
// [ ] TestParse_UnknownFieldReturnsError
// [ ] TestParse_WrongJSONTypeReturnsError
// [ ] TestParse_RunsValidate
// [ ] TestParse_MarshalThenParseRoundTrips
//       catches missing/misspelled json tags

// ----------- ICMP -----------
// [ ] TestICMP_DefaultCountIsOne
// DECIDE: upper bound on Count. Recommended: 10, since every ping adds to
// the check's runtime and must fit inside timeout_ms.
// [ ] TestICMP_CountOutOfRangeReturnsError

// ----------- TCP -----------
// [ ] TestTCP_MissingPortReturnsError
// [ ] TestTCP_PortOutOfRangeReturnsError
//       0, -1, 65536
// [ ] TestTCP_AddrJoinsHostAndPort
// [ ] TestTCP_AddrBracketsIPv6
//       "fe80::1" + 22 → "[fe80::1]:22" (use net.JoinHostPort)

// ----------- HTTP -----------
// DECIDE: default scheme. Recommended: "http". Most home-lab services are
// plain HTTP on the LAN, and https needs to be chosen on purpose because of
// TLS verification.
// [ ] TestHTTP_DefaultsSchemePathAndMethod
// [ ] TestHTTP_UnsupportedSchemeReturnsError
// [ ] TestHTTP_PathMustStartWithSlash
// DECIDE: allowed methods. Recommended: GET and HEAD only. A monitor should
// never change anything on the target.
// [ ] TestHTTP_UnsupportedMethodReturnsError
// [ ] TestHTTP_MethodIsUppercased
// [ ] TestHTTP_ExpectedStatusOutsideRangeReturnsError
//       each code must be 100–599
// [ ] TestHTTP_PortOutOfRangeReturnsError
// [ ] TestHTTP_URLOmitsDefaultPortForScheme
// [ ] TestHTTP_URLIncludesNonDefaultPort
// [ ] TestHTTP_URLBracketsIPv6

// ----------- DNS -----------
// [ ] TestDNS_MissingNameReturnsError
// [ ] TestDNS_DefaultRecordTypeIsA
// [ ] TestDNS_RecordTypeIsUppercased
// [ ] TestDNS_UnsupportedRecordTypeReturnsError
//       supported: A, AAAA, CNAME, MX, TXT
