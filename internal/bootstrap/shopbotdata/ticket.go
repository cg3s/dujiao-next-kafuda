package shopbotdata

import (
	"context"
	"errors"
	"net/url"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	ticketapp "github.com/dujiao-next/internal/modules/ticket/application"
	ticketcontract "github.com/dujiao-next/internal/modules/ticket/contract"
	ticketdomain "github.com/dujiao-next/internal/modules/ticket/domain"
)

func ticketError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ticketapp.ErrSensitive):
		return contract.ErrSensitive
	case errors.Is(err, ticketapp.ErrLimited):
		return contract.ErrLimited
	case errors.Is(err, ticketapp.ErrInvalid):
		return contract.ErrInvalidInput
	default:
		return contract.ErrUnavailable
	}
}

func (s *data) Tickets(userID uint, number string) ([]contract.Record, error) {
	if userID == 0 || len(number) > 64 {
		return nil, contract.ErrInvalidInput
	}
	if s.d.Tickets == nil {
		return nil, nil
	}
	actor := ticketapp.Actor{UserID: userID}
	var rows []ticketapp.TicketView
	var err error
	if number == "" {
		var page ticketapp.ListResult
		page, err = s.d.Tickets.List(actor, ticketcontract.Filter{Page: 1, PageSize: pageSize})
		rows = page.Items
	} else {
		var detail ticketapp.Detail
		detail, err = s.d.Tickets.Detail(context.Background(), actor, ticketapp.Ref{No: number})
		rows = []ticketapp.TicketView{detail.Ticket}
	}
	if errors.Is(err, ticketapp.ErrUnavailable) || errors.Is(err, ticketapp.ErrMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, ticketError(err)
	}
	records := make([]contract.Record, 0, len(rows))
	for _, t := range rows {
		// The member's version excludes private staff notes and assignment.
		records = append(records, contract.Record{
			Number: t.TicketNo, Status: t.Status, Revision: t.Version,
			Path: "/me/tickets?ticket_no=" + url.QueryEscape(t.TicketNo),
		})
	}
	return records, nil
}

// Keep eligibility, duplicate reservations, rate limits and sensitive text
// validation in the same application commands as the storefront.
func (s *data) OpenConsult(userID uint, requestID, body string) (string, error) {
	if userID == 0 || s.d.Tickets == nil {
		return "", contract.ErrUnavailable
	}
	result, err := s.d.Tickets.Execute(ticketapp.Actor{UserID: userID}, ticketapp.Ref{}, "create", ticketapp.Command{
		Business: "consult", Category: "other", RequestID: requestID, Body: body,
	})
	if err != nil {
		return "", ticketError(err)
	}
	if result.Duplicate {
		// No message was appended to the existing conversation.
		return result.TicketNo, contract.ErrDuplicate
	}
	return result.TicketNo, nil
}

func (s *data) Reply(userID uint, requestID, number, body string) error {
	if userID == 0 || s.d.Tickets == nil {
		return contract.ErrUnavailable
	}
	actor := ticketapp.Actor{UserID: userID}
	ref := ticketapp.Ref{No: number}
	detail, err := s.d.Tickets.Detail(context.Background(), actor, ref)
	if err != nil {
		return ticketError(err)
	}
	if detail.Ticket.Status == ticketdomain.StatusClosed {
		return contract.ErrUnavailable
	}
	_, err = s.d.Tickets.Execute(actor, ref, "messages", ticketapp.Command{
		RequestID: requestID, Version: detail.Ticket.Version, Body: body,
	})
	return ticketError(err)
}
