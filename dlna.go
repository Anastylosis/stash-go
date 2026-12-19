package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// DLNAStatus is what the server's DLNA service is doing.
type DLNAStatus struct {
	Running bool `json:"running"`
	// Until is when the current state ends, or nil for no end.
	Until *string `json:"until"`
	// RecentIPAddresses have asked the service for something lately.
	RecentIPAddresses []string `json:"recentIPAddresses"`
	// AllowedIPAddresses are the temporary grants.
	AllowedIPAddresses []DLNAIP `json:"allowedIPAddresses"`
}

// DLNAIP is one temporarily allowed address.
type DLNAIP struct {
	Address string `json:"ipAddress"`
	// Until is when the grant lapses, or nil for until restart.
	Until *string `json:"until"`
}

// DLNAStatus reports the DLNA service's state, recent callers and grants.
func (c *Client) DLNAStatus(ctx context.Context) (DLNAStatus, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ dlnaStatus { running until recentIPAddresses allowedIPAddresses { ipAddress until } } }`,
	})
	if err != nil {
		return DLNAStatus{}, fmt.Errorf("stash: reading DLNA status: %w", err)
	}
	var result struct {
		DLNAStatus DLNAStatus `json:"dlnaStatus"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return DLNAStatus{}, fmt.Errorf("stash: decoding DLNA status: %w", err)
	}
	return result.DLNAStatus, nil
}

// EnableDLNA starts DLNA for d, or until disabled when d is zero.
func (c *Client) EnableDLNA(ctx context.Context, d time.Duration) error {
	return c.dlnaSwitch(ctx, "enableDLNA", "EnableDLNAInput", d, nil)
}

// DisableDLNA stops DLNA for d, or until enabled when d is zero.
func (c *Client) DisableDLNA(ctx context.Context, d time.Duration) error {
	return c.dlnaSwitch(ctx, "disableDLNA", "DisableDLNAInput", d, nil)
}

// AllowDLNAIP lets one address use DLNA for d, or until restart when d is zero.
func (c *Client) AllowDLNAIP(ctx context.Context, address string, d time.Duration) error {
	if address == "" {
		return fmt.Errorf("stash: allowing a DLNA address: no address")
	}
	return c.dlnaSwitch(ctx, "addTempDLNAIP", "AddTempDLNAIPInput", d, map[string]any{"address": address})
}

// DisallowDLNAIP revokes a grant made by [Client.AllowDLNAIP].
func (c *Client) DisallowDLNAIP(ctx context.Context, address string) error {
	if address == "" {
		return fmt.Errorf("stash: revoking a DLNA address: no address")
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: RemoveTempDLNAIPInput!) { removeTempDLNAIP(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{"address": address}},
	})
	if err != nil {
		return fmt.Errorf("stash: revoking DLNA access for %s: %w", address, err)
	}
	return nil
}

// dlnaSwitch runs one of the four DLNA mutations.
func (c *Client) dlnaSwitch(ctx context.Context, mutation, inputType string, d time.Duration, input map[string]any) error {
	if input == nil {
		input = map[string]any{}
	}
	if d != 0 {
		// Stash counts whole minutes and reads no duration as "no expiry".
		minutes := int(d / time.Minute)
		if minutes == 0 {
			return fmt.Errorf("stash: %s: %s is less than the minute Stash counts in; pass 0 for no expiry", mutation, d)
		}
		input["duration"] = minutes
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ` + inputType + `!) { ` + mutation + `(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: %s: %w", mutation, err)
	}
	return nil
}
