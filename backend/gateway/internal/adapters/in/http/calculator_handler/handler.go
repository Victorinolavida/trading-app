package calculatorhandler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/victorinolavida/gateway/config"
	authmiddleware "github.com/victorinolavida/gateway/internal/adapters/in/http/middleware/auth_middleware"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/module"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/response"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	"github.com/victorinolavida/pkg/jwt"
)

type CalculatorHandler struct {
	service ports.CalculatorService
	jwt     ports.TokenVerifier
	config  *config.Config
}

var _ module.Module = (*CalculatorHandler)(nil)

func NewCalculatorHandler(conf *config.Config, service ports.CalculatorService) (*CalculatorHandler, error) {
	token, err := jwt.NewService(conf.Token)
	if err != nil {
		return nil, err
	}
	return &CalculatorHandler{service: service, jwt: token, config: conf}, nil
}

func (h *CalculatorHandler) SetTokenVerifier(v ports.TokenVerifier) { h.jwt = v }

func (h *CalculatorHandler) BasePath() string { return "/calculator" }

func (h *CalculatorHandler) Routes() http.Handler {
	r := chi.NewRouter()
	protected := r.With(authmiddleware.AuthMiddleware(h.jwt, &h.config.Cookie))
	protected.Post("/price", h.Price)
	protected.Post("/yield", h.Yield)
	protected.Post("/cashflows", h.Cashflows)
	return r
}

type request struct {
	SecurityID     string `json:"security_id"`
	SettlementDate string `json:"settlement_date"`
	Yield          string `json:"yield"`
	CleanPrice     string `json:"clean_price"`
}

// parse reads the body and writes the error response when it is not valid.
func parse(w http.ResponseWriter, r *http.Request, complete func(request) bool) (request, bool) {
	req, err := response.ParseBodyFromRequest[request](w, r)
	if err != nil {
		response.RenderBadRequest(w, err.Error())
		return request{}, false
	}
	if req.SecurityID == "" || !complete(req) {
		response.RenderBadRequest(w, "missing required calculator fields")
		return request{}, false
	}
	return req, true
}

func (h *CalculatorHandler) Price(w http.ResponseWriter, r *http.Request) {
	req, ok := parse(w, r, func(req request) bool { return req.SettlementDate != "" && req.Yield != "" })
	if !ok {
		return
	}
	result, err := h.service.Price(r.Context(), dtos.PriceRequest{SecurityID: req.SecurityID, SettlementDate: req.SettlementDate, Yield: req.Yield})
	if err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	response.RenderJson(w, result, http.StatusOK)
}

func (h *CalculatorHandler) Yield(w http.ResponseWriter, r *http.Request) {
	req, ok := parse(w, r, func(req request) bool { return req.SettlementDate != "" && req.CleanPrice != "" })
	if !ok {
		return
	}
	result, err := h.service.Yield(r.Context(), dtos.YieldRequest{SecurityID: req.SecurityID, SettlementDate: req.SettlementDate, CleanPrice: req.CleanPrice})
	if err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	response.RenderJson(w, result, http.StatusOK)
}

// Cashflows defaults to today when the request has no settlement date.
func (h *CalculatorHandler) Cashflows(w http.ResponseWriter, r *http.Request) {
	req, ok := parse(w, r, func(request) bool { return true })
	if !ok {
		return
	}
	result, err := h.service.Cashflows(r.Context(), dtos.CashflowsRequest{SecurityID: req.SecurityID, SettlementDate: req.SettlementDate})
	if err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	response.RenderJson(w, result, http.StatusOK)
}
