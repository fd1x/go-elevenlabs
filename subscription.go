package elevenlabs

import (
	"context"
	"time"
)

// Subscription is what the account's plan allows and what is used of it.
type Subscription struct {
	Tier string
	// Used and Limit are credits of the current period; Used may exceed Limit.
	Used, Limit int64
	// Resets is when the next period starts, zero if ElevenLabs does not say.
	Resets time.Time
}

// Subscription reads the account's plan.
func (c *Client) Subscription(ctx context.Context, key Key) (Subscription, error) {
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 20*time.Second))
	defer cancel()
	var answer struct {
		Tier   *string `json:"tier"`
		Used   *int64  `json:"character_count"`
		Limit  *int64  `json:"character_limit"`
		Resets *int64  `json:"next_character_count_reset_unix"`
	}
	if err := c.list(ctx, key, "/v1/user/subscription", &answer); err != nil {
		return Subscription{}, err
	}
	if answer.Tier == nil || answer.Used == nil || answer.Limit == nil {
		return Subscription{}, errShape
	}
	out := Subscription{Tier: *answer.Tier, Used: *answer.Used, Limit: *answer.Limit}
	if answer.Resets != nil && *answer.Resets > 0 {
		out.Resets = time.Unix(*answer.Resets, 0).UTC()
	}
	return out, nil
}
