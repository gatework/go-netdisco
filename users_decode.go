package netdisco

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strings"
)

// UnmarshalJSONFrom requires the role and token evidence supplied by /users.
// Missing flags must never be interpreted as an explicit denial of privilege.
func (u *User) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var row struct {
		Username         string         `json:"username"`
		FullName         *string        `json:"fullname"`
		Note             *string        `json:"note"`
		IsAdmin          *bool          `json:"admin"`
		CanControlPorts  *bool          `json:"port_control"`
		IsLDAP           *bool          `json:"ldap"`
		IsRADIUS         *bool          `json:"radius"`
		IsTACACS         *bool          `json:"tacacs"`
		IsTokenAuthOnly  *bool          `json:"token_auth_only"`
		TokenHint        jsontext.Value `json:"token_hint"`
		IsTokenPermanent *bool          `json:"token_permanent"`
		TokenACL         *string        `json:"token_acl"`
		LastOn           *string        `json:"last_on"`
	}
	if err := json.UnmarshalDecode(dec, &row, wireOptions, jsontext.AllowDuplicateNames(false)); err != nil {
		return err
	}
	if strings.TrimSpace(row.Username) == "" || row.IsAdmin == nil || row.CanControlPorts == nil ||
		row.IsLDAP == nil || row.IsRADIUS == nil || row.IsTACACS == nil || row.IsTokenAuthOnly == nil ||
		row.IsTokenPermanent == nil || row.TokenACL == nil || len(row.TokenHint) == 0 {
		return invalidResponse("incomplete user record")
	}
	var hint *string
	if err := json.Unmarshal(row.TokenHint, &hint); err != nil || hint != nil && len(*hint) != 8 {
		return invalidResponse("invalid token hint")
	}
	*u = User{
		Username: row.Username, FullName: row.FullName, Note: row.Note,
		IsAdmin: *row.IsAdmin, CanControlPorts: *row.CanControlPorts,
		IsLDAP: *row.IsLDAP, IsRADIUS: *row.IsRADIUS, IsTACACS: *row.IsTACACS,
		IsTokenAuthOnly: *row.IsTokenAuthOnly, IsTokenPermanent: *row.IsTokenPermanent,
		TokenHint: hint, TokenACL: *row.TokenACL, LastOn: row.LastOn,
	}
	return nil
}
