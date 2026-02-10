package gnmi

import "context"

// gNMI types - simplified implementation without proto dependencies
// In production, would use generated protobuf types

type CapabilityRequest struct{}

type CapabilityResponse struct {
	SupportedModels    []*ModelData
	SupportedEncodings []Encoding
	GNMIVersion        string
}

type ModelData struct {
	Name         string
	Organization string
	Version      string
}

type Encoding int32

const (
	EncodingJSON     Encoding = 0
	EncodingBYTES    Encoding = 1
	EncodingPROTO    Encoding = 2
	EncodingASCII    Encoding = 3
	EncodingJSONIETF Encoding = 4
)

type GetRequest struct {
	Prefix   *GNMIPath
	Path     []*GNMIPath
	Type     GetRequestDataType
	Encoding Encoding
}

type GetRequestDataType int32

const (
	GetRequestDataType_ALL    GetRequestDataType = 0
	GetRequestDataType_CONFIG GetRequestDataType = 1
	GetRequestDataType_STATE  GetRequestDataType = 2
)

type GetResponse struct {
	Notification []*Notification
}

type SetRequest struct {
	Prefix  *GNMIPath
	Delete  []*GNMIPath
	Replace []*GNMIUpdate
	Update  []*GNMIUpdate
}

type SetResponse struct {
	Prefix    *GNMIPath
	Response  []*UpdateResult
	Timestamp int64
}

type UpdateResult struct {
	Path *GNMIPath
	Op   UpdateResultOp
}

type UpdateResultOp int32

const (
	UpdateResultOpInvalid UpdateResultOp = 0
	UpdateResultOpDelete  UpdateResultOp = 1
	UpdateResultOpReplace UpdateResultOp = 2
	UpdateResultOpUpdate  UpdateResultOp = 3
)

type GNMIPath struct {
	Origin string
	Elem   []*PathElem
	Target string
}

type GNMIUpdate struct {
	Path *GNMIPath
	Val  *TypedValue
}

type TypedValue struct {
	Value isTypedValue_Value
}

type isTypedValue_Value interface {
	isTypedValue_Value()
}

type TypedValueStringVal struct {
	StringVal string
}

type TypedValueIntVal struct {
	IntVal int64
}

type TypedValueUintVal struct {
	UintVal uint64
}

type TypedValueBoolVal struct {
	BoolVal bool
}

type TypedValueBytesVal struct {
	BytesVal []byte
}

type TypedValueFloatVal struct {
	FloatVal float32
}

type TypedValueJsonVal struct {
	JsonVal []byte
}

type TypedValueJsonIetfVal struct {
	JsonIetfVal []byte
}

func (*TypedValueStringVal) isTypedValue_Value()   {}
func (*TypedValueIntVal) isTypedValue_Value()      {}
func (*TypedValueUintVal) isTypedValue_Value()     {}
func (*TypedValueBoolVal) isTypedValue_Value()     {}
func (*TypedValueBytesVal) isTypedValue_Value()    {}
func (*TypedValueFloatVal) isTypedValue_Value()    {}
func (*TypedValueJsonVal) isTypedValue_Value()     {}
func (*TypedValueJsonIetfVal) isTypedValue_Value() {}

func (tv *TypedValue) GetJsonIetfVal() []byte {
	if x, ok := tv.Value.(*TypedValueJsonIetfVal); ok {
		return x.JsonIetfVal
	}
	return nil
}

func (tv *TypedValue) GetStringVal() string {
	if x, ok := tv.Value.(*TypedValueStringVal); ok {
		return x.StringVal
	}
	return ""
}

// Notification represents a telemetry notification
type Notification struct {
	Timestamp int64
	Prefix    *GNMIPath
	Update    []*GNMIUpdate
	Delete    []*GNMIPath
	Atomic    bool
}

// SubscribeRequest represents a subscription request
type SubscribeRequest struct {
	Request isSubscribeRequest_Request
}

type isSubscribeRequest_Request interface {
	isSubscribeRequest_Request()
}

type SubscribeRequestSubscribe struct {
	Subscribe *SubscriptionList
}

type SubscribeRequestPoll struct {
	Poll *Poll
}

func (*SubscribeRequestSubscribe) isSubscribeRequest_Request() {}
func (*SubscribeRequestPoll) isSubscribeRequest_Request()      {}

func (sr *SubscribeRequest) GetSubscribe() *SubscriptionList {
	if x, ok := sr.Request.(*SubscribeRequestSubscribe); ok {
		return x.Subscribe
	}
	return nil
}

func (sr *SubscribeRequest) GetPoll() *Poll {
	if x, ok := sr.Request.(*SubscribeRequestPoll); ok {
		return x.Poll
	}
	return nil
}

type Poll struct{}

type SubscriptionList struct {
	Prefix       *GNMIPath
	Subscription []*SubscriptionPath
	Mode         SubscriptionListMode
	Encoding     Encoding
	UpdatesOnly  bool
}

type SubscriptionListMode int32

const (
	SubscriptionListMode_STREAM SubscriptionListMode = 0
	SubscriptionListMode_ONCE   SubscriptionListMode = 1
	SubscriptionListMode_POLL   SubscriptionListMode = 2
)

func (m SubscriptionListMode) String() string {
	switch m {
	case SubscriptionListMode_STREAM:
		return "STREAM"
	case SubscriptionListMode_ONCE:
		return "ONCE"
	case SubscriptionListMode_POLL:
		return "POLL"
	default:
		return "UNKNOWN"
	}
}

type SubscriptionPath struct {
	Path              *GNMIPath
	Mode              SubscriptionMode
	SampleInterval    uint64
	SuppressRedundant bool
	HeartbeatInterval uint64
}

type SubscriptionMode int32

const (
	SubscriptionMode_TARGET_DEFINED SubscriptionMode = 0
	SubscriptionMode_ON_CHANGE      SubscriptionMode = 1
	SubscriptionMode_SAMPLE         SubscriptionMode = 2
)

type SubscribeResponse struct {
	Response isSubscribeResponse_Response
}

type isSubscribeResponse_Response interface {
	isSubscribeResponse_Response()
}

type SubscribeResponseUpdate struct {
	Update *Notification
}

type SubscribeResponseSyncResponse struct {
	SyncResponse bool
}

func (*SubscribeResponseUpdate) isSubscribeResponse_Response()       {}
func (*SubscribeResponseSyncResponse) isSubscribeResponse_Response() {}

// GNMIServer interface
type GNMIServer interface {
	Capabilities(ctx context.Context, req *CapabilityRequest) (*CapabilityResponse, error)
	Get(ctx context.Context, req *GetRequest) (*GetResponse, error)
	Set(ctx context.Context, req *SetRequest) (*SetResponse, error)
	Subscribe(stream GNMISubscribeServer) error
}

type GNMISubscribeServer interface {
	Send(*SubscribeResponse) error
	Recv() (*SubscribeRequest, error)
}

func RegisterGNMIServer(s interface{}, srv GNMIServer) {
	// In production, would register with gRPC server
	// This is a simplified implementation
}

type Context interface{}

func context_TODO() Context {
	return nil
}
