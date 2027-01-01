package api

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	emailmock "github.com/victorinolavida/auth/internal/adapters/out/email/mock"
	emailsmtp "github.com/victorinolavida/auth/internal/adapters/out/email/smtp"
	"github.com/victorinolavida/auth/internal/adapters/out/postgres"
	"github.com/victorinolavida/auth/internal/application/ports"
	"github.com/victorinolavida/auth/internal/application/usecases/passwordreset"
)

func newPasswordReset(deps Deps, users ports.UserRepository) (*passwordreset.Usecase, error) {
	sender, err := newEmailSender(deps)
	if err != nil {
		return nil, err
	}
	reset, err := passwordreset.New(users, postgres.NewPasswordResetRepository(deps.Pool), sender, deps.PasswordReset.URL, deps.PasswordReset.TTL)
	if err != nil {
		return nil, fmt.Errorf("invalid password reset configuration: %w", err)
	}
	return reset, nil
}

func newEmailSender(deps Deps) (ports.EmailSender, error) {
	conf := deps.PasswordReset
	development := strings.EqualFold(deps.Env, "development")

	switch conf.Provider {
	case "mock":
		if !development {
			return nil, errors.New("mock email provider is development-only")
		}
		return emailmock.NewSender(func(message ports.Email) {
			slog.Info("development email captured", slog.String("to", message.To), slog.String("subject", message.Subject), slog.String("body", message.Text))
		}), nil
	case "mailpit":
		if !development {
			return nil, errors.New("mailpit email provider is development-only")
		}
		sender, err := emailsmtp.NewSender(conf.Mailpit.Host, conf.Mailpit.Port, conf.Mailpit.From)
		if err != nil {
			return nil, fmt.Errorf("invalid mailpit configuration: %w", err)
		}
		return sender, nil
	case "smtp":
		if !strings.HasPrefix(strings.ToLower(conf.URL), "https://") {
			return nil, errors.New("SMTP password reset requires an HTTPS reset URL")
		}
		smtp := conf.SMTP
		if v := os.Getenv("RESET_SMTP_USERNAME"); v != "" {
			smtp.Username = v
		}
		if v := os.Getenv("RESET_SMTP_PASSWORD"); v != "" {
			smtp.Password = v
		}
		sender, err := emailsmtp.NewAuthenticatedSender(smtp.Host, smtp.Port, smtp.From, smtp.Username, smtp.Password)
		if err != nil {
			return nil, fmt.Errorf("invalid SMTP configuration: %w", err)
		}
		return sender, nil
	default:
		return nil, errors.New("unsupported password reset email provider")
	}
}
