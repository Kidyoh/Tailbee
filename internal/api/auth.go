package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/sandbox"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

// UserView is an account as shown to clients.
type UserView struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role" enum:"admin,viewer"`
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"createdAt"`
	LastLogin time.Time `json:"lastLogin"`
}

func userView(u *storage.User) UserView {
	return UserView{ID: u.ID, Username: u.Username, Role: u.Role, Disabled: u.Disabled, CreatedAt: u.CreatedAt, LastLogin: u.LastLogin}
}

// Me is the signed-in caller.
type Me struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role" enum:"admin,viewer"`
	Via      string `json:"via" enum:"session,token,proxy,none"`
}

// SessionView is one of the caller's browser sessions.
type SessionView struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen"`
	ExpiresAt time.Time `json:"expiresAt"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Current   bool      `json:"current"`
}

type AuthStatusOutput struct {
	Body struct {
		Mode          string        `json:"mode" enum:"local,proxy,none"`
		SetupRequired bool          `json:"setupRequired"`
		User          *Me           `json:"user,omitempty"`
		Sandbox       *sandbox.Info `json:"sandbox,omitempty" doc:"Set on the public demo: the shared account anyone can sign in with"`
	}
}

type MeOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      Me
}

type CredentialsInput struct {
	Body struct {
		Username string `json:"username" minLength:"1" maxLength:"64"`
		Password string `json:"password" minLength:"1" maxLength:"1024"`
	}
}

type SetupInput struct {
	Body struct {
		Code     string `json:"code" minLength:"1" maxLength:"64" doc:"One-time setup code printed in the server log"`
		Username string `json:"username" minLength:"1" maxLength:"64"`
		Password string `json:"password" minLength:"1" maxLength:"1024"`
	}
}

type TokenCreated struct {
	Token storage.APIToken `json:"token"`
	Value string           `json:"value" doc:"The token itself; shown only once"`
}

func meFrom(p *auth.Principal) Me {
	return Me{ID: p.UserID, Username: p.Username, Role: p.Role, Via: p.Via}
}

func principal(ctx context.Context) (*auth.Principal, error) {
	p := auth.FromContext(ctx)
	if p == nil {
		return nil, huma.Error401Unauthorized("authentication required")
	}
	return p, nil
}

// localAccount refuses actions that need a stored account (not "none" mode).
func localAccount(p *auth.Principal) error {
	if p.UserID == 0 {
		return huma.Error400BadRequest("authentication is disabled (TAILBEE_AUTH=none); there is no account to manage")
	}
	return nil
}

func authError(err error) error {
	var rl *auth.RateLimitError
	switch {
	case errors.As(err, &rl):
		return huma.ErrorWithHeaders(huma.Error429TooManyRequests(rl.Error()), http.Header{"Retry-After": {strconv.Itoa(int(rl.Wait.Seconds()) + 1)}})
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrBadSetupToken):
		return huma.Error401Unauthorized(err.Error())
	case errors.Is(err, auth.ErrSetupDone):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, auth.ErrLastAdmin):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, sqlite.ErrConflict):
		return huma.Error409Conflict("that username is taken")
	case errors.Is(err, storage.ErrNotFound):
		return huma.Error404NotFound("not found")
	}
	return huma.Error400BadRequest(err.Error())
}

func (s *Server) noAuth() error {
	return huma.Error503ServiceUnavailable("authentication is not configured")
}

func (s *Server) registerAuth(api huma.API) {
	public := []map[string][]string{}

	huma.Register(api, huma.Operation{
		OperationID: "authStatus", Method: http.MethodGet, Path: "/api/v1/auth/status", Tags: []string{"auth"}, Security: public,
		Summary: "Authentication mode, whether first-run setup is pending, and the signed-in user",
	}, func(ctx context.Context, _ *struct{}) (*AuthStatusOutput, error) {
		out := &AuthStatusOutput{}
		out.Body.Mode = auth.ModeNone
		if s.Auth != nil {
			out.Body.Mode = s.Auth.Mode()
			out.Body.SetupRequired = s.Auth.SetupRequired()
		}
		if p := auth.FromContext(ctx); p != nil {
			me := meFrom(p)
			out.Body.User = &me
		}
		if s.Sandbox != nil {
			info := s.Sandbox.Info()
			out.Body.Sandbox = &info
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "authSetup", Method: http.MethodPost, Path: "/api/v1/auth/setup", Tags: []string{"auth"}, Security: public,
		Summary: "Create the first admin account with the one-time setup code", Errors: []int{401, 409, 429},
	}, func(ctx context.Context, in *SetupInput) (*MeOutput, error) {
		if s.Auth == nil {
			return nil, s.noAuth()
		}
		c := auth.ClientFromContext(ctx)
		u, tok, err := s.Auth.Setup(ctx, in.Body.Code, in.Body.Username, in.Body.Password, c.IP, c.UserAgent)
		if err != nil {
			return nil, authError(err)
		}
		return &MeOutput{SetCookie: s.Auth.SessionCookie(tok, c.Secure), Body: Me{ID: u.ID, Username: u.Username, Role: u.Role, Via: "session"}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "authLogin", Method: http.MethodPost, Path: "/api/v1/auth/login", Tags: []string{"auth"}, Security: public,
		Summary: "Sign in; sets the session cookie", Errors: []int{401, 429},
	}, func(ctx context.Context, in *CredentialsInput) (*MeOutput, error) {
		if s.Auth == nil {
			return nil, s.noAuth()
		}
		c := auth.ClientFromContext(ctx)
		u, tok, err := s.Auth.Login(ctx, in.Body.Username, in.Body.Password, c.IP, c.UserAgent)
		if err != nil {
			return nil, authError(err)
		}
		return &MeOutput{SetCookie: s.Auth.SessionCookie(tok, c.Secure), Body: Me{ID: u.ID, Username: u.Username, Role: u.Role, Via: "session"}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "authLogout", Method: http.MethodPost, Path: "/api/v1/auth/logout", Tags: []string{"auth"},
		Summary: "Sign out of this session", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct {
		SetCookie http.Cookie `header:"Set-Cookie"`
	}, error) {
		if s.Auth == nil {
			return nil, s.noAuth()
		}
		s.Auth.Logout(ctx, auth.FromContext(ctx))
		out := &struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
		}{SetCookie: s.Auth.SessionCookie("", auth.ClientFromContext(ctx).Secure)}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "authMe", Method: http.MethodGet, Path: "/api/v1/auth/me", Tags: []string{"auth"}, Summary: "The signed-in user",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body Me }, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		return &struct{ Body Me }{Body: meFrom(p)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "changePassword", Method: http.MethodPost, Path: "/api/v1/auth/password", Tags: []string{"auth"},
		Summary: "Change your password (signs out your other sessions)", DefaultStatus: http.StatusNoContent, Errors: []int{400, 429},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Current string `json:"current" minLength:"1"`
			New     string `json:"new" minLength:"1" maxLength:"1024"`
		}
	}) (*struct{}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := localAccount(p); err != nil {
			return nil, err
		}
		if s.Auth.Mode() == auth.ModeProxy {
			return nil, huma.Error400BadRequest("passwords are managed by your identity provider")
		}
		if err := s.Auth.ChangePassword(ctx, p, in.Body.Current, in.Body.New); err != nil {
			return nil, authError(err)
		}
		return &struct{}{}, nil
	})

	// ---- sessions ----

	huma.Register(api, huma.Operation{
		OperationID: "listSessions", Method: http.MethodGet, Path: "/api/v1/auth/sessions", Tags: []string{"auth"}, Summary: "Your browser sessions",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []SessionView }, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		out := &struct{ Body []SessionView }{Body: []SessionView{}}
		if p.UserID == 0 {
			return out, nil
		}
		list, err := s.Auth.Store().Sessions(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			if s.Sandbox != nil && x.ID != p.SessionID {
				continue // visitors share the demo account; don't show each other's devices
			}
			out.Body = append(out.Body, SessionView{ID: x.ID, CreatedAt: x.CreatedAt, LastSeen: x.LastSeen, ExpiresAt: x.ExpiresAt, IP: x.IP, UserAgent: x.UserAgent, Current: x.ID == p.SessionID})
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "revokeSession", Method: http.MethodDelete, Path: "/api/v1/auth/sessions/{id}", Tags: []string{"auth"},
		Summary: "Sign out one of your sessions", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := localAccount(p); err != nil {
			return nil, err
		}
		n, err := s.Auth.Store().DeleteSessions(ctx, p.UserID, in.ID, 0)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, huma.Error404NotFound("session not found")
		}
		return &struct{}{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "revokeOtherSessions", Method: http.MethodPost, Path: "/api/v1/auth/sessions/revoke-others", Tags: []string{"auth"},
		Summary: "Sign out everywhere else",
	}, func(ctx context.Context, _ *struct{}) (*struct {
		Body struct {
			Revoked int64 `json:"revoked"`
		}
	}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := localAccount(p); err != nil {
			return nil, err
		}
		n, err := s.Auth.Store().DeleteSessions(ctx, p.UserID, 0, p.SessionID)
		if err != nil {
			return nil, err
		}
		out := &struct {
			Body struct {
				Revoked int64 `json:"revoked"`
			}
		}{}
		out.Body.Revoked = n
		return out, nil
	})

	// ---- API tokens ----

	huma.Register(api, huma.Operation{
		OperationID: "listTokens", Method: http.MethodGet, Path: "/api/v1/auth/tokens", Tags: []string{"auth"}, Summary: "Your API tokens",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []storage.APIToken }, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		out := &struct{ Body []storage.APIToken }{Body: []storage.APIToken{}}
		if p.UserID == 0 {
			return out, nil
		}
		list, err := s.Auth.Store().Tokens(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		out.Body = list
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createToken", Method: http.MethodPost, Path: "/api/v1/auth/tokens", Tags: []string{"auth"},
		Summary: "Create an API token (Authorization: Bearer tbee_…); it acts with your role", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		Body struct {
			Name          string `json:"name" minLength:"1" maxLength:"100"`
			ExpiresInDays int    `json:"expiresInDays,omitempty" minimum:"0" maximum:"3650" doc:"0 = never"`
		}
	}) (*struct{ Body TokenCreated }, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := localAccount(p); err != nil {
			return nil, err
		}
		t, plain, err := s.Auth.CreateToken(ctx, p, in.Body.Name, time.Duration(in.Body.ExpiresInDays)*24*time.Hour)
		if err != nil {
			return nil, authError(err)
		}
		return &struct{ Body TokenCreated }{Body: TokenCreated{Token: *t, Value: plain}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "deleteToken", Method: http.MethodDelete, Path: "/api/v1/auth/tokens/{id}", Tags: []string{"auth"},
		Summary: "Revoke an API token", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := localAccount(p); err != nil {
			return nil, err
		}
		if err := s.Auth.Store().DeleteToken(ctx, p.UserID, in.ID); err != nil {
			return nil, authError(err)
		}
		return &struct{}{}, nil
	})

	// ---- users (admin) ----

	huma.Register(api, huma.Operation{
		OperationID: "listUsers", Method: http.MethodGet, Path: "/api/v1/users", Tags: []string{"users"}, Summary: "All accounts (admin)",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []UserView }, error) {
		if s.Auth == nil {
			return &struct{ Body []UserView }{Body: []UserView{}}, nil
		}
		list, err := s.Auth.Store().Users(ctx)
		if err != nil {
			return nil, err
		}
		out := &struct{ Body []UserView }{Body: make([]UserView, 0, len(list))}
		for i := range list {
			out.Body = append(out.Body, userView(&list[i]))
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createUser", Method: http.MethodPost, Path: "/api/v1/users", Tags: []string{"users"},
		Summary: "Create an account (admin)", DefaultStatus: http.StatusCreated, Errors: []int{400, 409},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Username string `json:"username" minLength:"1" maxLength:"64"`
			Password string `json:"password" minLength:"1" maxLength:"1024"`
			Role     string `json:"role" enum:"admin,viewer"`
		}
	}) (*struct{ Body UserView }, error) {
		if s.Auth == nil {
			return nil, s.noAuth()
		}
		u, err := s.Auth.CreateUser(ctx, in.Body.Username, in.Body.Password, in.Body.Role)
		if err != nil {
			return nil, authError(err)
		}
		return &struct{ Body UserView }{Body: userView(u)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "updateUser", Method: http.MethodPatch, Path: "/api/v1/users/{id}", Tags: []string{"users"},
		Summary: "Change an account's role, disable it, or set a new password (admin)", Errors: []int{400, 404, 409},
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		Body struct {
			Role     *string `json:"role,omitempty" enum:"admin,viewer" required:"false"`
			Disabled *bool   `json:"disabled,omitempty" required:"false"`
			Password *string `json:"password,omitempty" maxLength:"1024" required:"false" doc:"Sets a new password and signs the user out everywhere"`
		}
	}) (*struct{ Body UserView }, error) {
		if s.Auth == nil {
			return nil, s.noAuth()
		}
		if p := auth.FromContext(ctx); p != nil && p.UserID == in.ID && in.Body.Disabled != nil && *in.Body.Disabled {
			return nil, huma.Error400BadRequest("you cannot disable your own account")
		}
		u, err := s.Auth.UpdateUser(ctx, in.ID, in.Body.Role, in.Body.Disabled)
		if err != nil {
			return nil, authError(err)
		}
		if in.Body.Password != nil {
			if err := s.Auth.SetPassword(ctx, in.ID, *in.Body.Password); err != nil {
				return nil, authError(err)
			}
		}
		return &struct{ Body UserView }{Body: userView(u)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "deleteUser", Method: http.MethodDelete, Path: "/api/v1/users/{id}", Tags: []string{"users"},
		Summary: "Delete an account (admin)", DefaultStatus: http.StatusNoContent, Errors: []int{400, 404, 409},
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		if s.Auth == nil {
			return nil, s.noAuth()
		}
		if p := auth.FromContext(ctx); p != nil && p.UserID == in.ID {
			return nil, huma.Error400BadRequest("you cannot delete your own account")
		}
		if err := s.Auth.DeleteUser(ctx, in.ID); err != nil {
			return nil, authError(err)
		}
		return &struct{}{}, nil
	})
}
