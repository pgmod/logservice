package telegram

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/pgmod/logservice/internal/store"
)

type Client struct {
	bot    *bot.Bot
	chatID int64
}

func New(token string, chatID int64) (*Client, error) {
	b, err := bot.New(token)
	if err != nil {
		return nil, fmt.Errorf("create telegram bot: %w", err)
	}
	return &Client{bot: b, chatID: chatID}, nil
}

func (c *Client) Send(ctx context.Context, msg store.Message) {
	text := formatMessage(msg)

	params := &bot.SendMessageParams{
		ChatID: c.chatID,
		Text:   text,
	}
	if msg.Markdown {
		params.ParseMode = models.ParseModeMarkdown
		params.Text = formatMessageMarkdown(msg)
	}

	if _, err := c.bot.SendMessage(ctx, params); err != nil {
		log.Printf("telegram send error (topic=%s): %v", msg.Topic, err)
	}
}

func formatMessage(msg store.Message) string {
	var b strings.Builder
	b.WriteString("[")
	b.WriteString(msg.Topic)
	b.WriteString("]")
	if msg.Title != "" {
		b.WriteString(" ")
		b.WriteString(msg.Title)
	}
	if len(msg.Tags) > 0 {
		b.WriteString("\nTags: ")
		b.WriteString(strings.Join(msg.Tags, ", "))
	}
	b.WriteString(fmt.Sprintf("\nPriority: %d\n\n", msg.Priority))
	b.WriteString(msg.Message)
	return b.String()
}

func formatMessageMarkdown(msg store.Message) string {
	var b strings.Builder
	b.WriteString("*\\[")
	b.WriteString(escapeMarkdown(msg.Topic))
	b.WriteString("\\]*")
	if msg.Title != "" {
		b.WriteString(" *")
		b.WriteString(escapeMarkdown(msg.Title))
		b.WriteString("*")
	}
	if len(msg.Tags) > 0 {
		b.WriteString("\nTags: ")
		b.WriteString(escapeMarkdown(strings.Join(msg.Tags, ", ")))
	}
	b.WriteString(fmt.Sprintf("\nPriority: %d\n\n", msg.Priority))
	b.WriteString(escapeMarkdown(msg.Message))
	return b.String()
}

func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer(
		"_", "\\_",
		"+", "\\+",
		"[", "\\[",
		"]", "\\]",
		"(", "\\(",
		")", "\\)",
		".", "\\.",
		"=", "\\=",
		"-", "\\-",
	)
	return replacer.Replace(s)
}
