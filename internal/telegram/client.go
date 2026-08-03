package telegram

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"log"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/pgmod/logservice/internal/store"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const maxTelegramLen = 4096

type Client struct {
	bot     *bot.Bot
	chatIDs []int64
}

func New(token string, chatIDs []int64) (*Client, error) {
	b, err := bot.New(token)
	if err != nil {
		return nil, fmt.Errorf("create telegram bot: %w", err)
	}
	ids := make([]int64, len(chatIDs))
	copy(ids, chatIDs)
	return &Client{bot: b, chatIDs: ids}, nil
}

func (c *Client) Send(ctx context.Context, msg store.Message) {
	text := formatHTML(msg)
	for _, chatID := range c.chatIDs {
		if _, err := c.bot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID:    chatID,
			Text:      text,
			ParseMode: models.ParseModeHTML,
			LinkPreviewOptions: &models.LinkPreviewOptions{
				IsDisabled: bot.True(),
			},
		}); err != nil {
			log.Printf("telegram send error (topic=%s chat=%d): %v", msg.Topic, chatID, err)
		}
	}
}

func formatHTML(msg store.Message) string {
	var b strings.Builder

	emojis, plainTags := splitTags(msg.Tags)
	if emojis != "" {
		b.WriteString(emojis)
		b.WriteString(" ")
	}

	if msg.Title != "" {
		b.WriteString("<b>")
		b.WriteString(html.EscapeString(msg.Title))
		b.WriteString("</b>\n")
	}

	meta := make([]string, 0, 2)
	meta = append(meta, "<code>"+html.EscapeString(msg.Topic)+"</code>")
	if len(plainTags) > 0 {
		escaped := make([]string, 0, len(plainTags))
		for _, tag := range plainTags {
			escaped = append(escaped, html.EscapeString(tag))
		}
		meta = append(meta, strings.Join(escaped, ", "))
	}
	b.WriteString(strings.Join(meta, " · "))

	body := strings.TrimSpace(msg.Message)
	if body != "" {
		b.WriteString("\n\n")
		if msg.Markdown {
			b.WriteString(markdownToHTML(body))
		} else {
			b.WriteString(html.EscapeString(body))
		}
	}

	out := b.String()
	if len(out) <= maxTelegramLen {
		return out
	}
	return truncatePlain(out, maxTelegramLen)
}

func splitTags(tags []string) (emojis string, plain []string) {
	var emojiBuilder strings.Builder
	for _, tag := range tags {
		if emoji, ok := emojiByTag[tag]; ok {
			emojiBuilder.WriteString(emoji)
			continue
		}
		plain = append(plain, tag)
	}
	return emojiBuilder.String(), plain
}

func markdownToHTML(src string) string {
	md := goldmark.New(
		goldmark.WithRenderer(
			renderer.NewRenderer(
				renderer.WithNodeRenderers(
					util.Prioritized(&tgRenderer{}, 1000),
				),
			),
		),
	)
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return html.EscapeString(src)
	}
	return strings.TrimSpace(buf.String())
}

type tgRenderer struct{}

func (r *tgRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindDocument, r.renderDocument)
	reg.Register(ast.KindParagraph, r.renderParagraph)
	reg.Register(ast.KindHeading, r.renderHeading)
	reg.Register(ast.KindText, r.renderText)
	reg.Register(ast.KindString, r.renderString)
	reg.Register(ast.KindEmphasis, r.renderEmphasis)
	reg.Register(ast.KindCodeSpan, r.renderCodeSpan)
	reg.Register(ast.KindLink, r.renderLink)
	reg.Register(ast.KindAutoLink, r.renderAutoLink)
	reg.Register(ast.KindImage, r.renderImage)
	reg.Register(ast.KindFencedCodeBlock, r.renderFencedCode)
	reg.Register(ast.KindCodeBlock, r.renderCodeBlock)
	reg.Register(ast.KindList, r.renderList)
	reg.Register(ast.KindListItem, r.renderListItem)
	reg.Register(ast.KindBlockquote, r.renderBlockquote)
	reg.Register(ast.KindThematicBreak, r.renderThematicBreak)
	reg.Register(ast.KindHTMLBlock, r.renderSkip)
	reg.Register(ast.KindRawHTML, r.renderSkip)
}

func (r *tgRenderer) renderDocument(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_ = w
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderParagraph(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		return ast.WalkContinue, nil
	}
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderHeading(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "<b>")
		return ast.WalkContinue, nil
	}
	_, _ = io.WriteString(w, "</b>")
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderText(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Text)
	_, _ = io.WriteString(w, html.EscapeString(string(n.Segment.Value(source))))
	if n.HardLineBreak() {
		_, _ = io.WriteString(w, "\n")
	} else if n.SoftLineBreak() {
		_, _ = io.WriteString(w, "\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderString(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.String)
	_, _ = io.WriteString(w, html.EscapeString(string(n.Value)))
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderEmphasis(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Emphasis)
	tag := "i"
	if n.Level >= 2 {
		tag = "b"
	}
	if entering {
		_, _ = io.WriteString(w, "<"+tag+">")
	} else {
		_, _ = io.WriteString(w, "</"+tag+">")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderCodeSpan(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "<code>")
		for c := node.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				_, _ = io.WriteString(w, html.EscapeString(string(t.Segment.Value(source))))
			}
		}
		return ast.WalkSkipChildren, nil
	}
	_, _ = io.WriteString(w, "</code>")
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Link)
	if entering {
		_, _ = io.WriteString(w, `<a href="`)
		_, _ = io.WriteString(w, html.EscapeString(string(n.Destination)))
		_, _ = io.WriteString(w, `">`)
		return ast.WalkContinue, nil
	}
	_, _ = io.WriteString(w, "</a>")
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderAutoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.AutoLink)
	url := string(n.URL(source))
	label := html.EscapeString(string(n.Label(source)))
	if label == "" {
		label = html.EscapeString(url)
	}
	_, _ = io.WriteString(w, `<a href="`+html.EscapeString(url)+`">`+label+`</a>`)
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Image)
	url := html.EscapeString(string(n.Destination))
	var alt strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			alt.WriteString(string(t.Segment.Value(source)))
		}
	}
	label := alt.String()
	if label == "" {
		label = "image"
	}
	_, _ = io.WriteString(w, `<a href="`+url+`">`+html.EscapeString(label)+`</a>`)
	return ast.WalkSkipChildren, nil
}

func (r *tgRenderer) renderFencedCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	writeCodeBlock(w, source, n.Lines())
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.CodeBlock)
	writeCodeBlock(w, source, n.Lines())
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func writeCodeBlock(w util.BufWriter, source []byte, lines *text.Segments) {
	_, _ = io.WriteString(w, "<pre>")
	for i := 0; i < lines.Len(); i++ {
		line := lines.At(i)
		_, _ = io.WriteString(w, html.EscapeString(string(line.Value(source))))
	}
	_, _ = io.WriteString(w, "</pre>")
}

func (r *tgRenderer) renderList(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		return ast.WalkContinue, nil
	}
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderListItem(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "• ")
		return ast.WalkContinue, nil
	}
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderBlockquote(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "<blockquote>")
		return ast.WalkContinue, nil
	}
	_, _ = io.WriteString(w, "</blockquote>")
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderThematicBreak(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	_, _ = io.WriteString(w, "———")
	if node.NextSibling() != nil {
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func (r *tgRenderer) renderSkip(_ util.BufWriter, _ []byte, _ ast.Node, _ bool) (ast.WalkStatus, error) {
	return ast.WalkSkipChildren, nil
}

func truncatePlain(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit - 3
	if cut < 0 {
		cut = 0
	}
	return s[:cut] + "..."
}
