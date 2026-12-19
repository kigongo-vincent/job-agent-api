// Package google calls Gmail and Google Calendar on a user's behalf.
package google

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"app/models"
	"app/support/apierror"
	"app/support/googlescopes"
)

var (
	ErrNotConnected = apierror.New(http.StatusConflict, "google_not_connected", "Connect Google in Settings first.")
	ErrReconnect    = apierror.New(http.StatusConflict, "google_reconnect", "Google access has expired. Reconnect it in Settings.")
	ErrNotFound     = apierror.New(http.StatusNotFound, "google_not_found", "Google couldn't find that file, or Njia can't open it.")
	errGoogle       = apierror.New(http.StatusBadGateway, "google_failed", "Google didn't accept the request. Try again in a minute.")
)

// accessToken returns a live access token, refreshing and saving it when it
// is about to expire.
func accessToken(ctx context.Context, user *models.User) (string, error) {
	if user.GoogleToken == nil || user.GoogleToken.Value.Access == "" {
		return "", ErrNotConnected
	}
	token := user.GoogleToken.Value
	if token.ExpiresAt.IsZero() || date.Now(ctx).Add(time.Minute).Before(token.ExpiresAt) {
		return token.Access, nil
	}
	if token.Refresh == "" {
		return "", ErrReconnect
	}

	fresh, err := refresh(ctx, token.Refresh, "")
	if err != nil {
		return "", err
	}

	token.Access = fresh.AccessToken
	token.ExpiresAt = date.Now(ctx).Add(time.Duration(fresh.ExpiresIn) * time.Second)
	if err := model.Update(ctx, user, db.Values{"google_token": crypt.NewEncrypted[social.Token](token)}); err != nil {
		return "", err
	}

	return token.Access, nil
}

type refreshed struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

// refresh trades a refresh token for an access token, limited to scope unless
// it's empty.
func refresh(ctx context.Context, refreshToken, scope string) (refreshed, error) {
	client := config.From(ctx).Social.Google
	if client == nil {
		return refreshed{}, ErrNotConnected
	}
	form := url.Values{
		"client_id":     {client.ClientID},
		"client_secret": {client.ClientSecret},
		"refresh_token": {refreshToken},
		"grant_type":    {"refresh_token"},
	}
	if scope != "" {
		form.Set("scope", scope)
	}
	res, err := httpclient.Form(form).Post(ctx, "https://oauth2.googleapis.com/token")
	if err != nil {
		return refreshed{}, fmt.Errorf("refreshing google token: %w", err)
	}
	if res.ClientError() {
		return refreshed{}, ErrReconnect
	}
	if res.Failed() {
		return refreshed{}, errGoogle
	}
	fresh, err := res.JSON[refreshed]()
	if err != nil {
		return refreshed{}, fmt.Errorf("reading refreshed google token: %w", err)
	}

	return fresh, nil
}

// DriveOnlyToken issues an access token that reaches nothing but the Drive
// files the user picks, safe to give their browser. It refuses any token that
// turns out to carry more, such as Gmail.
func DriveOnlyToken(ctx context.Context, user *models.User) (token string, expiresIn int, err error) {
	if user.GoogleToken == nil || user.GoogleToken.Value.Refresh == "" {
		return "", 0, ErrReconnect
	}
	fresh, err := refresh(ctx, user.GoogleToken.Value.Refresh, googlescopes.Drive)
	if err != nil {
		return "", 0, err
	}
	if strings.TrimSpace(fresh.Scope) != googlescopes.Drive {
		return "", 0, errors.New("google issued a token for more than Drive")
	}

	return fresh.AccessToken, fresh.ExpiresIn, nil
}

// call sends one JSON request to a Google API and decodes the answer into T.
// A nil body sends none.
func call[T any](ctx context.Context, user *models.User, method, endpoint string, body any) (T, error) {
	return send[T](ctx, user, method, endpoint, func(c *httpclient.Client) *httpclient.Client {
		if body == nil {
			return c
		}
		return c.JSON(body)
	})
}

func send[T any](ctx context.Context, user *models.User, method, endpoint string, build func(*httpclient.Client) *httpclient.Client) (T, error) {
	var zero T
	res, err := do(ctx, user, method, endpoint, build)
	if err != nil {
		return zero, err
	}

	return res.JSON[T]()
}

func do(ctx context.Context, user *models.User, method, endpoint string, build func(*httpclient.Client) *httpclient.Client) (*httpclient.Response, error) {
	access, err := accessToken(ctx, user)
	if err != nil {
		return nil, err
	}
	res, err := build(httpclient.Token(access)).Send(ctx, method, endpoint)
	if err != nil {
		return nil, fmt.Errorf("calling google: %w", err)
	}
	switch {
	case res.Status == http.StatusUnauthorized, res.Status == http.StatusForbidden:
		return nil, ErrReconnect
	case res.Status == http.StatusNotFound:
		return nil, ErrNotFound
	case res.Failed():
		return nil, errGoogle.With(map[string]string{"detail": res.Text()})
	}

	return res, nil
}

// Mail is an email sent from the user's own Gmail address. HTML wins over
// Text when both are set.
type Mail struct {
	To          string
	Subject     string
	HTML        string
	Text        string
	Attachments []Attachment
}

// Attachment is one file attached to a Mail.
type Attachment struct {
	Name string
	Mime string
	Data []byte
}

// Sent identifies a message Gmail accepted.
type Sent struct {
	ID       string `json:"id"`
	ThreadID string `json:"threadId"`
}

// SendMail sends m from user's Gmail. It goes through Gmail's upload endpoint
// so attachments can reach Gmail's 35 MB limit rather than the JSON one.
func SendMail(ctx context.Context, user *models.User, m Mail) (Sent, error) {
	raw := message(user, m)

	return send[Sent](ctx, user, http.MethodPost, "https://gmail.googleapis.com/upload/gmail/v1/users/me/messages/send?uploadType=media", func(c *httpclient.Client) *httpclient.Client {
		return c.Body(raw, "message/rfc822")
	})
}

func message(user *models.User, m Mail) []byte {
	var raw bytes.Buffer
	fmt.Fprintf(&raw, "From: %s <%s>\r\n", mime.QEncoding.Encode("utf-8", user.Name), user.Email)
	fmt.Fprintf(&raw, "To: %s\r\n", m.To)
	fmt.Fprintf(&raw, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	raw.WriteString("MIME-Version: 1.0\r\n")

	bodyType, body := "text/plain", m.Text
	if m.HTML != "" {
		bodyType, body = "text/html", m.HTML
	}
	part := func(header string, data []byte) {
		raw.WriteString(header + "Content-Transfer-Encoding: base64\r\n\r\n")
		raw.WriteString(wrap(base64.StdEncoding.EncodeToString(data), 76) + "\r\n")
	}
	if len(m.Attachments) == 0 {
		part("Content-Type: "+bodyType+"; charset=UTF-8\r\n", []byte(body))
		return raw.Bytes()
	}

	boundary := "njia-" + rand.Text()
	fmt.Fprintf(&raw, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&raw, "--%s\r\n", boundary)
	part("Content-Type: "+bodyType+"; charset=UTF-8\r\n", []byte(body))
	for _, file := range m.Attachments {
		name := mime.QEncoding.Encode("utf-8", file.Name)
		fmt.Fprintf(&raw, "--%s\r\n", boundary)
		part(fmt.Sprintf("Content-Type: %s; name=%q\r\nContent-Disposition: attachment; filename=%q\r\n", cmp.Or(file.Mime, "application/octet-stream"), name, name), file.Data)
	}
	fmt.Fprintf(&raw, "--%s--\r\n", boundary)

	return raw.Bytes()
}

// Message is one email in the user's mailbox, with the headers Njia reads.
type Message struct {
	ID       string
	ThreadID string
	From     string
	Subject  string
	Snippet  string
	Received time.Time
}

type gmailMessage struct {
	ID           string `json:"id"`
	ThreadID     string `json:"threadId"`
	Snippet      string `json:"snippet"`
	InternalDate string `json:"internalDate"`
	Payload      struct {
		Headers []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"headers"`
	} `json:"payload"`
}

func (g gmailMessage) message() Message {
	m := Message{ID: g.ID, ThreadID: g.ThreadID, Snippet: html.UnescapeString(g.Snippet)}
	for _, h := range g.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			m.From = h.Value
		case "subject":
			m.Subject = h.Value
		}
	}
	if ms, err := strconv.ParseInt(g.InternalDate, 10, 64); err == nil {
		m.Received = time.UnixMilli(ms).UTC()
	}

	return m
}

const metadata = "format=metadata&metadataHeaders=From&metadataHeaders=Subject"

// Thread returns every message in one Gmail thread.
func Thread(ctx context.Context, user *models.User, id string) ([]Message, error) {
	thread, err := call[struct {
		Messages []gmailMessage `json:"messages"`
	}](ctx, user, http.MethodGet, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?"+metadata, nil)
	if err != nil {
		return nil, err
	}
	messages := make([]Message, len(thread.Messages))
	for i, m := range thread.Messages {
		messages[i] = m.message()
	}

	return messages, nil
}

// Search returns up to 20 messages matching a Gmail search query.
func Search(ctx context.Context, user *models.User, query string) ([]Message, error) {
	found, err := call[struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}](ctx, user, http.MethodGet, "https://gmail.googleapis.com/gmail/v1/users/me/messages?maxResults=20&q="+url.QueryEscape(query), nil)
	if err != nil {
		return nil, err
	}
	messages := make([]Message, 0, len(found.Messages))
	for _, ref := range found.Messages {
		m, err := call[gmailMessage](ctx, user, http.MethodGet, "https://gmail.googleapis.com/gmail/v1/users/me/messages/"+url.PathEscape(ref.ID)+"?"+metadata, nil)
		if err != nil {
			return nil, err
		}
		messages = append(messages, m.message())
	}

	return messages, nil
}

// Event is a calendar event on the user's primary calendar.
type Event struct {
	Title       string
	Description string
	Start, End  time.Time
	Attendees   []string
}

// CreateEvent adds e to user's primary calendar, emails invites to its
// attendees, and returns the event's link in Google Calendar.
func CreateEvent(ctx context.Context, user *models.User, e Event) (string, error) {
	attendees := make([]map[string]string, len(e.Attendees))
	for i, email := range e.Attendees {
		attendees[i] = map[string]string{"email": email}
	}
	created, err := call[struct {
		HTMLLink string `json:"htmlLink"`
	}](ctx, user, http.MethodPost, "https://www.googleapis.com/calendar/v3/calendars/primary/events?sendUpdates=all", map[string]any{
		"summary":     e.Title,
		"description": e.Description,
		"start":       map[string]string{"dateTime": e.Start.Format(time.RFC3339)},
		"end":         map[string]string{"dateTime": e.End.Format(time.RFC3339)},
		"attendees":   attendees,
	})

	return created.HTMLLink, err
}

func wrap(s string, width int) string {
	var b strings.Builder
	for len(s) > width {
		b.WriteString(s[:width] + "\r\n")
		s = s[width:]
	}
	b.WriteString(s)

	return b.String()
}
