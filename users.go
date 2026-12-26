package netdisco

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// Users manages administrative user and token operations.
type Users struct{ client *Client }

// User contains token status, never the full token.
type User struct {
	Username         string  `json:"username"`
	FullName         *string `json:"fullname"`
	Note             *string `json:"note"`
	IsAdmin          bool    `json:"admin"`
	CanControlPorts  bool    `json:"port_control"`
	IsLDAP           bool    `json:"ldap"`
	IsRADIUS         bool    `json:"radius"`
	IsTACACS         bool    `json:"tacacs"`
	IsTokenAuthOnly  bool    `json:"token_auth_only"`
	TokenHint        *string `json:"token_hint"`
	IsTokenPermanent bool    `json:"token_permanent"`
	TokenACL         string  `json:"token_acl"`
	LastOn           *string `json:"last_on"`
}

// TokenRequest provisions a user if absent and issues or renews its token in
// the default authentication database. TokenACL nil preserves the current ACL;
// a pointer to "" clears it. Permanent is subject to server configuration.
type TokenRequest struct {
	Username  string  `json:"username"`
	Permanent bool    `json:"permanent"`
	TokenACL  *string `json:"token_acl,omitzero"`
}

// List returns users in the selected tenant, requiring api_admin.
func (u *Users) List(ctx context.Context) ([]User, error) {
	return get[[]User](ctx, u.owner(), apiPath("users"), nil)
}

// IssueToken returns the actual grant, which may differ from Permanent requested.
// The server must confirm the requested username before the token is returned.
func (u *Users) IssueToken(ctx context.Context, request TokenRequest) (Token, error) {
	if strings.TrimSpace(request.Username) == "" {
		return Token{}, invalidArgument("username is required")
	}
	grant, err := send[tokenGrant](ctx, u.owner(), http.MethodPost, apiPath("user"), nil, request)
	if err != nil {
		return Token{}, err
	}
	if err := validateAPIKey(grant.APIKey); err != nil {
		return Token{}, unconfirmed(invalidResponse("invalid token grant"))
	}
	if grant.Username != request.Username {
		return Token{}, unconfirmed(ErrIdentityMismatch)
	}
	if grant.Permanent == nil {
		return Token{}, unconfirmed(invalidResponse("missing token permanence"))
	}
	return grant.token(), nil
}

// RevokeToken explicitly revokes a user's token in the default authentication
// database. It requires api_admin and confirmation of the requested username.
func (u *Users) RevokeToken(ctx context.Context, username string) error {
	if strings.TrimSpace(username) == "" {
		return invalidArgument("username is required")
	}
	request := struct {
		Username string `json:"username"`
		Revoke   bool   `json:"revoke"`
	}{Username: username, Revoke: true}
	result, err := send[struct {
		Error    *rejection `json:"error"`
		Revoked  *bool      `json:"revoked"`
		Username string     `json:"username"`
	}](
		ctx, u.owner(), http.MethodPost, apiPath("user"), nil, request,
	)
	if err != nil {
		return err
	}
	if result.Revoked == nil {
		return unconfirmed(invalidResponse("missing revocation acknowledgement"))
	}
	if !*result.Revoked {
		return errors.New("netdisco: token revocation was not confirmed")
	}
	if result.Username != username {
		return unconfirmed(ErrIdentityMismatch)
	}
	return nil
}

func (u *Users) owner() *Client {
	if u == nil {
		return nil
	}
	return u.client
}
