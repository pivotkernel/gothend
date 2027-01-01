package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap/zapcore"
)

// mattermostPayload is the incoming-webhook request body.
type mattermostPayload struct {
	Channel     string                 `json:"channel,omitempty"`
	Attachments []mattermostAttachment `json:"attachments"`
}

type mattermostAttachment struct {
	Fallback string            `json:"fallback"`
	Color    string            `json:"color"`
	Title    string            `json:"title"`
	Text     string            `json:"text"`
	Fields   []mattermostField `json:"fields,omitempty"`
	Footer   string            `json:"footer,omitempty"`
}

type mattermostField struct {
	Title string `json:"title"`
	Value string `json:"value"`
	Short bool   `json:"short"`
}

// levelColor maps zap levels to Mattermost attachment sidebar colours.
func levelColor(lvl zapcore.Level) string {
	switch {
	case lvl >= zapcore.DPanicLevel:
		return "#8B0000" // dark red — panic / fatal
	default:
		return "#FF0000" // red — error
	}
}

// levelEmoji returns an emoji prefix for the log level.
func levelEmoji(lvl zapcore.Level) string {
	switch {
	case lvl >= zapcore.DPanicLevel:
		return "💀"
	default:
		return "🚨"
	}
}

// MattermostCore is a zapcore.Core that forwards Error+ entries to a
// Mattermost incoming webhook. Writes are fire-and-forget goroutines so
// they never block the caller.
type MattermostCore struct {
	webhookURL string
	channel    string // optional channel override
	appName    string
	env        string
	fields     []zapcore.Field
	client     *http.Client
}

func NewMattermostCore(webhookURL, channel, appName, env string) *MattermostCore {
	return &MattermostCore{
		webhookURL: webhookURL,
		channel:    channel,
		appName:    appName,
		env:        env,
		client:     &http.Client{Timeout: 5 * time.Second},
	}
}

// Enabled returns true only for Error and above so info/debug logs are ignored.
func (c *MattermostCore) Enabled(level zapcore.Level) bool {
	return level >= zapcore.ErrorLevel
}

// With accumulates structured fields (called when logger.With(...) is used).
func (c *MattermostCore) With(fields []zapcore.Field) zapcore.Core {
	clone := &MattermostCore{
		webhookURL: c.webhookURL,
		channel:    c.channel,
		appName:    c.appName,
		env:        c.env,
		client:     c.client,
		fields:     make([]zapcore.Field, len(c.fields), len(c.fields)+len(fields)),
	}
	copy(clone.fields, c.fields)
	clone.fields = append(clone.fields, fields...)
	return clone
}

func (c *MattermostCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return checked.AddCore(entry, c)
	}
	return checked
}

// Write posts the log entry to Mattermost in a background goroutine.
func (c *MattermostCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	all := append(c.fields, fields...)
	go c.post(entry, all)
	return nil
}

func (c *MattermostCore) Sync() error { return nil }

// post builds the Mattermost payload and sends it.
func (c *MattermostCore) post(entry zapcore.Entry, fields []zapcore.Field) {
	// Render all structured fields as a pretty-printed JSON block.
	raw := PretifyZapFields(entry, fields)
	text := fmt.Sprintf("```json\n%s```", string(raw))

	emoji := levelEmoji(entry.Level)
	title := fmt.Sprintf("%s %s  |  %s  |  %s",
		emoji, entry.Level.CapitalString(), c.appName, c.env)

	// Base attachment fields — always present.
	attFields := []mattermostField{
		{Title: "Message", Value: entry.Message, Short: false},
		{Title: "Caller", Value: entry.Caller.TrimmedPath(), Short: true},
		{Title: "Time", Value: entry.Time.UTC().Format(time.RFC3339), Short: true},
	}

	// Promote well-known request-context fields into dedicated attachment rows
	// so the Mattermost notification is immediately actionable without having
	// to parse the JSON block.
	for _, f := range fields {
		switch f.Key {
		case "id", "remote_ip", "method", "path", "http_code", "latency":
			var val string
			switch f.Type {
			case zapcore.StringType:
				val = f.String
			case zapcore.Int64Type, zapcore.Int32Type, zapcore.Int16Type, zapcore.Int8Type:
				val = fmt.Sprintf("%d", f.Integer)
			case zapcore.DurationType:
				val = time.Duration(f.Integer).String()
			default:
				val = fmt.Sprintf("%v", f)
			}
			attFields = append(attFields, mattermostField{
				Title: f.Key,
				Value: val,
				Short: true,
			})
		}
	}

	attachment := mattermostAttachment{
		Fallback: fmt.Sprintf("[%s] %s: %s", c.env, entry.Level.CapitalString(), entry.Message),
		Color:    levelColor(entry.Level),
		Title:    title,
		Text:     text,
		Fields:   attFields,
		Footer:   c.appName,
	}

	p := mattermostPayload{
		Channel:     c.channel,
		Attachments: []mattermostAttachment{attachment},
	}

	body, err := json.Marshal(p)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webhookURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
}
