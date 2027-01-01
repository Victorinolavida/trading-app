package api

import (
	"errors"

	"github.com/victorinolavida/orders/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
)

func invalid(message string) error {
	return apperror.New(apperror.InvalidArgument, message)
}

func mapError(err error) error {
	switch {
	case errors.Is(err, domainerrors.ErrOrderNotFound),
		errors.Is(err, domainerrors.ErrTradeNotFound):
		return apperror.Wrap(apperror.NotFound, err.Error(), err)

	case errors.Is(err, domainerrors.ErrOrderAlreadyCanceled),
		errors.Is(err, domainerrors.ErrOrderNotActive),
		errors.Is(err, domainerrors.ErrCannotCancelMarketOrder):
		return apperror.Wrap(apperror.Conflict, err.Error(), err)

	case errors.Is(err, domainerrors.ErrInvalidTraderID),
		errors.Is(err, domainerrors.ErrInvalidSecurityID),
		errors.Is(err, domainerrors.ErrSecurityNotFound), // the order is at fault, not a missing order
		errors.Is(err, domainerrors.ErrInvalidPrice),
		errors.Is(err, domainerrors.ErrInvalidYield),
		errors.Is(err, domainerrors.ErrInvalidQuantity),
		errors.Is(err, domainerrors.ErrInvalidNominalValue),
		errors.Is(err, domainerrors.ErrPriceInMarketOrder),
		errors.Is(err, domainerrors.ErrQtyTooLarge),
		errors.Is(err, domainerrors.ErrYieldInMarketOrder),
		errors.Is(err, domainerrors.ErrInvalidFX),
		errors.Is(err, domainerrors.ErrInvalidDirection),
		errors.Is(err, domainerrors.ErrInvalidOrderType),
		errors.Is(err, domainerrors.ErrInvalidOrderStatus),
		errors.Is(err, domainerrors.ErrInvalidOrderId),
		errors.Is(err, domainerrors.ErrInvalidExpiration),
		errors.Is(err, domainerrors.ErrMarketOrderExpiration),
		errors.Is(err, domainerrors.ErrInvalidTakerID),
		errors.Is(err, domainerrors.ErrInvalidMakerID),
		errors.Is(err, domainerrors.ErrNotComputable):
		return apperror.Wrap(apperror.InvalidArgument, err.Error(), err)

	case errors.Is(err, domainerrors.ErrCalculatorUnavailable):
		return apperror.Wrap(apperror.Unavailable, err.Error(), err)

	default:
		return apperror.Wrap(apperror.Internal, "orders request failed", err)
	}
}
