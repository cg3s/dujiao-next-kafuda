package groupbuy

import (
	"context"
	"time"
)

type GroupNotifier interface {
	NotifyGroupBuy(context.Context, uint, string) error
}

func NewNotifier(bot GroupNotifier) func(uint, string, string) error {
	if bot == nil {
		return nil
	}
	return func(userID uint, _ string, kind string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return bot.NotifyGroupBuy(ctx, userID, kind)
	}
}
