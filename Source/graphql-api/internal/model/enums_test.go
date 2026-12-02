package model

// ============================================================================
// Implementation order: 5 of 10
// Depends on: nothing
// Unblocks:   checkconfig (#7), check.Spec (#8), DeviceSpec (#9)
// ============================================================================
//
// The DB stores these values as plain text, so Go is the only place they're
// checked. Each type gets a strict Valid() for values read from the DB, and a
// forgiving Parse for input from the UI and the AI assistant.
//
// Suggested API (model/enums.go and model/errors.go):
//
//	func (s CheckState) Valid() bool
//
//	type CheckType string // checks.type
//	const (
//		CheckICMP CheckType = "icmp"
//		CheckTCP  CheckType = "tcp"
//		CheckHTTP CheckType = "http"
//		CheckDNS  CheckType = "dns"
//	)
//	func ParseCheckType(s string) (CheckType, error)
//	func (t CheckType) Valid() bool
//
//	type SystemRole string // devices.system_role
//	const (
//		RoleGateway  SystemRole = "gateway"
//		RoleInternet SystemRole = "internet"
//		RoleDNS      SystemRole = "dns"
//	)
//	func ParseSystemRole(s string) (SystemRole, error)
//	func (r SystemRole) Valid() bool
//
//	type Actor string // audit_log.actor
//	const (
//		ActorUser      Actor = "user"
//		ActorAssistant Actor = "assistant"
//		ActorSystem    Actor = "system"
//	)
//	func (a Actor) Valid() bool
//
//	var (
//		ErrUnknownCheckType  = errors.New(...)
//		ErrUnknownSystemRole = errors.New(...)
//	)

// ----------- CheckState -----------
// [ ] TestCheckState_ValidForAllFourStates
// [ ] TestCheckState_InvalidForEmptyAndUnrecognised
// Refactor step once green: have statemachine's Status.Validate call
// s.State.Valid() instead of its own switch. status_test.go should stay green.

// ----------- CheckType -----------
// [ ] TestCheckType_ValuesMatchDBText
//       "icmp", "tcp", "http", "dns" so a rename can't silently break stored rows
// [ ] TestCheckType_ValidForEachKnownType
// [ ] TestCheckType_InvalidForEmptyAndUnrecognised
// [ ] TestParseCheckType_AcceptsEachKnownType
// DECIDE: should Parse accept "HTTP" and " tcp "? Recommended: yes (trim and
// lowercase), since the AI assistant will send all sorts of casing. Valid()
// stays strict.
// [ ] TestParseCheckType_IsCaseInsensitiveAndTrimsSpace
// [ ] TestParseCheckType_EmptyReturnsError
// [ ] TestParseCheckType_UnrecognisedReturnsErrUnknownCheckType
// [ ] TestParseCheckType_ErrorMessageListsAllowedValues
//       gives the AI something to correct itself with

// ----------- SystemRole -----------
// [ ] TestSystemRole_ValuesMatchSQL
//       must equal the literals in DB/functions/050_get_network_health.sql
// [ ] TestParseSystemRole_AcceptsEachKnownRole
// [ ] TestParseSystemRole_IsCaseInsensitiveAndTrimsSpace
// [ ] TestParseSystemRole_UnrecognisedReturnsErrUnknownSystemRole

// ----------- Actor -----------
// [ ] TestActor_ValidForEachKnownActor
// [ ] TestActor_InvalidForEmptyAndUnrecognised
