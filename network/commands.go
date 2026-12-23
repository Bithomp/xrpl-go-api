package network

import (
	"context"
	"errors"

	"github.com/Bithomp/xrpl-go-api/methods"
	"github.com/Bithomp/xrpl-go-api/models"
)

// GetAccountInfo returns the account_info result from the client's ledger network.
func (c *Client) GetAccountInfo(ctx context.Context, account string, options ...methods.AccountInfoOptions) (*methods.AccountInfo, error) {
	var option methods.AccountInfoOptions
	switch len(options) {
	case 0:
	case 1:
		option = options[0]
		if option.Connection == (*Connection)(nil) {
			option.Connection = nil
		}
	default:
		return nil, ErrTooManyParameters
	}
	request, err := option.PrepareRequest(account)
	if err != nil {
		return nil, err
	}

	var response methods.AccountInfoResponse
	if option.Connection == nil {
		err = c.requestRead(ctx, request, &response)
	} else {
		err = option.Connection.Request(ctx, request, &response)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if err := response.Result.Normalize(); err != nil {
		return nil, err
	}
	return &response.Result, nil
}

// GetAccountInfoData returns the account object from GetAccountInfo.
func (c *Client) GetAccountInfoData(ctx context.Context, account string, options ...methods.AccountInfoOptions) (*models.AccountData, error) {
	info, err := c.GetAccountInfo(ctx, account, options...)
	if err != nil {
		return nil, err
	}
	return info.AccountData, nil
}

// IsActivated reports whether the account exists on the validated ledger.
// Only an actNotFound response returns false without an error.
func (c *Client) IsActivated(ctx context.Context, account string) (bool, error) {
	_, err := c.GetAccountInfo(ctx, account)
	if err == nil {
		return true, nil
	}
	if responseErr, ok := errors.AsType[*ResponseError](err); ok && responseErr.Response.Error == "actNotFound" {
		return false, nil
	}
	return false, err
}

// GetServerInfo sends a server_info request to a connected endpoint.
// A URL or type selector requires a matching endpoint.
func (c *Client) GetServerInfo(ctx context.Context, options ...methods.ServerInfoOptions) (*methods.ServerInfo, error) {
	if len(options) > 1 {
		return nil, ErrTooManyParameters
	}
	var option methods.ServerInfoOptions
	if len(options) == 1 {
		option = options[0]
	}

	var info *methods.ServerInfo
	fetch := func(connection *Connection) error {
		session := connection.activeSession()
		if session == nil {
			return ErrDisconnected
		}
		result, _, err := connection.fetchServerInfo(ctx, session)
		if err == nil {
			info = &result
		}
		return err
	}

	switch connection := option.Connection.(type) {
	case nil:
	case *Connection:
		if connection != nil {
			err := fetch(connection)
			return info, err
		}
	default:
		var response methods.ServerInfoResponse
		if err := connection.Request(ctx, methods.NewServerInfoRequest(), &response); err != nil {
			return nil, err
		}
		info, err := response.Result.DecodeInfo()
		if err != nil {
			return nil, err
		}
		return &info, nil
	}
	err := c.readFromConnections(ctx, ConnectionFilter{URL: option.URL, Type: option.Type, Strict: true}, fetch)
	return info, err
}
