package costgraph

import (
	"context"
	"errors"

	"github.com/baselinehq/costgraph-go/internal/api"
)

// ConnectFocusPullIntegration connects a provider whose billing data CostGraph
// pulls on a schedule. The API verifies the credentials by reading a day of
// billing data before it stores them, so a successful call means the settings
// work. The response carries the public fpc_ connection id only; use
// ListConnections to resolve the internal UUID when one is needed.
func (c *Client) ConnectFocusPullIntegration(ctx context.Context, request FocusPullConnectRequest) (*FocusPullConnection, error) {
	response, err := c.api.ConnectFocusPullIntegration(ctx, request)
	result, err := decode[api.FocusPullConnectResponse]("connect FOCUS pull integration", response, err)
	if err != nil {
		return nil, err
	}
	if result.Data.ConnectionID == "" {
		return nil, errors.New("connect FOCUS pull integration: missing connection id in CostGraph API response")
	}
	return &result.Data, nil
}
