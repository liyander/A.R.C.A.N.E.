package notify

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Discord and Slack incoming webhooks. Both authenticate with the webhook URL
// alone, so the whole URL is the credential and also the destination.

const (
	discordContentLimit = 2000 // characters in "content"
	slackTextLimit      = 3000 // practical limit for one section's mrkdwn text
)

type discordChannel struct{}

func (discordChannel) Kind() string              { return KindDiscord }
func (discordChannel) DefaultRatePerMin() int    { return 30 }
func (discordChannel) SecretKeys() []string      { return []string{"webhook"} }
func (discordChannel) DestinationKeys() []string { return []string{"webhook"} }
func (discordChannel) Validate(cfg map[string]any) error {
	hook := cfgString(cfg, "webhook")
	if hook == "" {
		return errors.New("missing Webhook URL")
	}
	if err := validateHTTPURL(hook); err != nil {
		return fmt.Errorf("invalid Webhook URL: %w", err)
	}
	return nil
}

func (c discordChannel) Send(ctx context.Context, cfg map[string]any, m Message) (int, error) {
	if err := c.Validate(cfg); err != nil {
		return 0, Permanent(err)
	}
	title := "**" + markdownEscape(markdownTitle(m)) + "**\n"
	body, kept := markdownBody(m, discordContentLimit*3) // bytes; trimmed to characters below
	content := TruncateRunes(title+body, discordContentLimit)
	payload := map[string]any{"content": content, "allowed_mentions": map[string]any{"parse": []string{}}}
	if name := cfgString(cfg, "username"); name != "" {
		payload["username"] = name
	}
	if _, err := doJSON(ctx, "POST", cfgString(cfg, "webhook"), nil, payload); err != nil {
		return 0, err
	}
	return kept, nil
}

type slackChannel struct{}

func (slackChannel) Kind() string              { return KindSlack }
func (slackChannel) DefaultRatePerMin() int    { return 60 }
func (slackChannel) SecretKeys() []string      { return []string{"webhook"} }
func (slackChannel) DestinationKeys() []string { return []string{"webhook"} }
func (slackChannel) Validate(cfg map[string]any) error {
	hook := cfgString(cfg, "webhook")
	if hook == "" {
		return errors.New("missing Webhook URL")
	}
	if err := validateHTTPURL(hook); err != nil {
		return fmt.Errorf("invalid Webhook URL: %w", err)
	}
	return nil
}

var (
	mdLinkRe   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
	mdBoldRe   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdEscapeRe = regexp.MustCompile(`\\([\\` + "`" + `*_{}\[\]()#+\-.!|>~])`)
	mdHeadRe   = regexp.MustCompile(`(?m)^#{1,6}\s*(.+)$`)
)

// slackMrkdwn converts the shared markdown body to Slack mrkdwn.
func slackMrkdwn(s string) string {
	s = mdEscapeRe.ReplaceAllString(s, "$1")
	s = mdLinkRe.ReplaceAllString(s, "<$2|$1>")
	s = mdBoldRe.ReplaceAllString(s, "*$1*")
	s = mdHeadRe.ReplaceAllString(s, "*$1*")
	return s
}

func (c slackChannel) Send(ctx context.Context, cfg map[string]any, m Message) (int, error) {
	if err := c.Validate(cfg); err != nil {
		return 0, Permanent(err)
	}
	body, kept := markdownBody(m, slackTextLimit*3)
	text := TruncateRunes(slackMrkdwn(body), slackTextLimit)
	title := markdownTitle(m)
	payload := map[string]any{
		"text": title, // notification fallback
		"blocks": []any{
			map[string]any{"type": "header", "text": map[string]any{"type": "plain_text", "text": TruncateRunes(title, 150)}},
			map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": strings.TrimSpace(text)}},
		},
	}
	if _, err := doJSON(ctx, "POST", cfgString(cfg, "webhook"), nil, payload); err != nil {
		return 0, err
	}
	return kept, nil
}
