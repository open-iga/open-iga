package domain

// SourceIdentityStatus is the state of a person in the source system.
type SourceIdentityStatus string

const (
	// SourceIdentityPending is a person who did not start yet, e.g. a new hire.
	SourceIdentityPending  SourceIdentityStatus = "pending"
	SourceIdentityActive   SourceIdentityStatus = "active"
	SourceIdentityInactive SourceIdentityStatus = "inactive"
)

// IdentityListInput asks for one page of the source's people; a nil Cursor means the first page.
type IdentityListInput struct {
	Tenant ConnectorTenant `json:"tenant"`
	Cursor *string         `json:"cursor,omitempty"`
}

// SourceIdentity is one person in the source. IdentityID is the stable id in the source, never the email.
type SourceIdentity struct {
	IdentityID string               `json:"identityId"`
	Status     SourceIdentityStatus `json:"status"`
	// Email is empty when the source has none yet, e.g. for a new hire.
	Email     string `json:"email,omitempty"`
	Firstname string `json:"firstname"`
	Lastname  string `json:"lastname"`
	// ManagerID is the IdentityID of the manager in the same source.
	ManagerID string   `json:"managerId,omitempty"`
	Metadata  Metadata `json:"metadata,omitempty"`
}

// IdentityListOutput is one page; an empty NextCursor means it was the last page.
type IdentityListOutput struct {
	Identities []SourceIdentity `json:"identities"`
	NextCursor string           `json:"nextCursor,omitempty"`
}

func (IdentityListInput) Kind() ConnectorKind { return IdentityKind }
func (IdentityListInput) Type() string        { return "list" }
func (IdentityListInput) DecodeOutput(raw []byte) (ConnectorOutput, error) {
	return decodeOutput[IdentityListOutput](raw)
}
func (IdentityListOutput) connectorOutput() {} // marker only, no behavior
