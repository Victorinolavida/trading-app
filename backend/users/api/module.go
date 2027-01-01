// Package api is the public boundary of the users bounded context.
package api

import (
	"context"
	"log/slog"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/victorinolavida/auth/config"
	"github.com/victorinolavida/auth/internal/adapters/out/postgres"
	"github.com/victorinolavida/auth/internal/application/usecases/login"
	"github.com/victorinolavida/auth/internal/application/usecases/register"
	"github.com/victorinolavida/auth/internal/application/usecases/whoami"
	"github.com/victorinolavida/pkg/apperror"
	pkgconfig "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
)

// Schema is the Postgres schema owned by this module.
const Schema = "users"

// Session is returned by Login and Register.
type Session struct {
	UserID    string
	FirstName string
	LastName  string
	Token     string
}

// User is the user representation exposed across module boundaries.
type User struct {
	ID        string
	Email     string
	FirstName string
	LastName  string
	// SessionVersion changes on a password reset and invalidates older tokens.
	SessionVersion int64
}

// RegisterCommand is the input of Register.
type RegisterCommand struct {
	Email     string
	FirstName string
	LastName  string
	Password  string
}

type passwordResetUsecase interface {
	Request(context.Context, string) error
	Confirm(context.Context, string, string) error
}

// Deps are the resources and settings the module needs. The caller owns the pool.
type Deps struct {
	Pool          *pgxpool.Pool
	Env           string
	Token         pkgconfig.TokenConfig
	PasswordReset config.PasswordReset
}

// Module is the in-process users module.
type Module struct {
	register      *register.Usecase
	login         *login.Usecase
	whoami        *whoami.Usecase
	passwordReset passwordResetUsecase // nil when the feature is disabled
}

// New wires the users module on top of a pool bound to its schema.
func New(deps Deps) (*Module, error) {
	repo := postgres.NewUserRepository(deps.Pool)
	tokens, err := jwt.NewService(deps.Token)
	if err != nil {
		return nil, err
	}
	m := &Module{
		register: register.New(repo, tokens),
		login:    login.New(repo, tokens),
		whoami:   whoami.New(repo),
	}
	if deps.PasswordReset.Enabled {
		reset, err := newPasswordReset(deps, repo)
		if err != nil {
			return nil, err
		}
		m.passwordReset = reset
	}
	return m, nil
}

// Register creates a user and returns a signed token.
func (m *Module) Register(ctx context.Context, cmd RegisterCommand) (Session, error) {
	command := register.Command{
		Email:     strings.TrimSpace(cmd.Email),
		Password:  strings.TrimSpace(cmd.Password),
		LastName:  strings.TrimSpace(cmd.LastName),
		FirstName: strings.TrimSpace(cmd.FirstName),
	}
	if command.Password == "" || command.Email == "" || command.LastName == "" || command.FirstName == "" {
		return Session{}, fail(ctx, "register", errMissingFields)
	}
	res, err := m.register.Execute(ctx, command)
	if err != nil {
		return Session{}, fail(ctx, "register", err)
	}
	return Session{UserID: res.User.ID, FirstName: res.User.FirstName, LastName: res.User.LastName, Token: res.Token}, nil
}

// Login authenticates a user and returns a signed token.
func (m *Module) Login(ctx context.Context, email, password string) (Session, error) {
	command := login.Command{Email: strings.TrimSpace(email), Password: strings.TrimSpace(password)}
	if command.Password == "" || command.Email == "" {
		return Session{}, fail(ctx, "login", errMissingFields)
	}
	res, err := m.login.Execute(ctx, command)
	if err != nil {
		return Session{}, fail(ctx, "login", err)
	}
	return Session{UserID: res.User.ID, FirstName: res.User.FirstName, LastName: res.User.LastName, Token: res.Token}, nil
}

// Whoami returns the user with the given id.
func (m *Module) Whoami(ctx context.Context, userID string) (User, error) {
	command := whoami.Command{UserID: strings.TrimSpace(userID)}
	if command.UserID == "" {
		return User{}, fail(ctx, "whoami", errMissingFields)
	}
	res, err := m.whoami.Execute(ctx, command)
	if err != nil {
		return User{}, fail(ctx, "whoami", err)
	}
	return User{
		ID:             res.UserID,
		Email:          res.Email,
		FirstName:      res.FirstName,
		LastName:       res.LastName,
		SessionVersion: res.SessionVersion,
	}, nil
}

// RequestPasswordReset emails a reset link. It does not reveal whether the user
// exists or whether the email was delivered.
func (m *Module) RequestPasswordReset(ctx context.Context, email string) error {
	if m.passwordReset == nil {
		return errResetDisabled
	}
	if err := m.passwordReset.Request(ctx, strings.TrimSpace(email)); err != nil {
		slog.Error("password reset request could not be processed",
			slog.String("request_id", middleware.GetReqID(ctx)), slog.Any("error", err))
	}
	return nil
}

// ConfirmPasswordReset changes the password of the user the token was sent to.
func (m *Module) ConfirmPasswordReset(ctx context.Context, token, newPassword string) error {
	if m.passwordReset == nil {
		return errResetDisabled
	}
	if err := m.passwordReset.Confirm(ctx, token, newPassword); err != nil {
		return fail(ctx, "confirm_password_reset", err)
	}
	return nil
}

var (
	errMissingFields = apperror.New(apperror.InvalidArgument, "missing required fields")
	errResetDisabled = apperror.New(apperror.Internal, "password reset is not available")
)
