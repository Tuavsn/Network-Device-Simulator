package device

type AdminState string

const (
	AdminStateEnable  AdminState = "enable"
	AdminStateDisable AdminState = "disable"
)

type OperState string

const (
	OperStateUp      OperState = "up"
	OperStateDown    OperState = "down"
	OperStateTesting OperState = "testing"
	OperStateUnknown OperState = "unknown"
)