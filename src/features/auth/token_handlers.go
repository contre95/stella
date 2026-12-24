package auth

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/contre95/stella/src/features/hosting/respond"
	"github.com/gofiber/fiber/v2"
)

const (
	dateLayout = "2006-01-02"
	// defaultTokenDays is the expiry preselected for a new token.
	defaultTokenDays = 90
)

// TokenHandler serves the API token management UI at /settings/tokens.
type TokenHandler struct {
	svc *Service
}

// NewTokenHandler returns a handler for the token management pages.
func (s *Service) NewTokenHandler() *TokenHandler {
	return &TokenHandler{svc: s}
}

type scopeOption struct {
	Value       string
	Description string
	Checked     bool
}

// tokenForm is the view model of the fields shared by the create and edit forms.
type tokenForm struct {
	Scopes  []scopeOption
	Expires string // date input value
	Never   bool
	Errors  TokenErrors
}

func newTokenForm(checked []string, expires string, never bool) tokenForm {
	f := tokenForm{Expires: expires, Never: never}
	for _, info := range ScopeCatalog() {
		f.Scopes = append(f.Scopes, scopeOption{
			Value:       string(info.Scope),
			Description: info.Description,
			Checked:     slices.Contains(checked, string(info.Scope)),
		})
	}
	return f
}

type tokenView struct {
	ID       string
	Name     string
	Masked   string
	Scopes   string
	Created  string
	Expires  string
	Expired  bool
	LastUsed string
	Form     tokenForm
	Open     bool // edit form shown expanded
}

func formatDay(unix int64) string {
	if unix == 0 {
		return "never"
	}
	return time.Unix(unix, 0).Format(dateLayout)
}

func defaultExpiry() string {
	return time.Now().AddDate(0, 0, defaultTokenDays).Format(dateLayout)
}

func toView(t *APIToken) tokenView {
	scopes := strings.Fields(t.Scopes.String())
	expires := defaultExpiry()
	if t.Expires != 0 {
		expires = formatDay(t.Expires)
	}
	return tokenView{
		ID:       t.ID,
		Name:     t.Name,
		Masked:   t.MaskedToken(),
		Scopes:   strings.Join(scopes, ", "),
		Created:  formatDay(t.Created),
		Expires:  formatDay(t.Expires),
		Expired:  t.Expires != 0 && t.Expires <= time.Now().Unix(),
		LastUsed: formatDay(t.LastUsed),
		Form:     newTokenForm(scopes, expires, t.Expires == 0),
	}
}

// submission is the token form as posted.
type submission struct {
	name    string
	scopes  []string
	expires string
	never   bool
}

func readSubmission(c *fiber.Ctx) submission {
	sub := submission{
		name:    c.FormValue("name"),
		expires: c.FormValue("expires"),
		never:   c.FormValue("never") != "",
	}
	args := c.Request().PostArgs()
	for _, v := range args.PeekMulti("scopes") {
		sub.scopes = append(sub.scopes, string(v))
	}
	return sub
}

// request converts the submitted form. The token stays valid through the end of
// the chosen day.
func (s submission) request() (TokenRequest, TokenErrors) {
	req := TokenRequest{Name: s.name, Scopes: s.scopes}
	if s.never {
		return req, nil
	}
	day, err := time.ParseInLocation(dateLayout, s.expires, time.Local)
	if err != nil {
		return req, TokenErrors{"expires": "Pick an expiry date or select never expires"}
	}
	req.Expires = day.AddDate(0, 0, 1).Add(-time.Second)
	return req, nil
}

func (s submission) form(errs TokenErrors) tokenForm {
	f := newTokenForm(s.scopes, s.expires, s.never)
	f.Errors = errs
	return f
}

// settingsData assembles the view model for /settings/tokens.
func (h *TokenHandler) settingsData(c *fiber.Ctx) (fiber.Map, error) {
	tokens, err := h.svc.ListAPITokens(c.Context(), UserID(c))
	if err != nil {
		return nil, err
	}
	views := make([]tokenView, len(tokens))
	for i, t := range tokens {
		views[i] = toView(t)
	}
	return fiber.Map{
		"Tokens": views,
		"Name":   "",
		"Form":   newTokenForm(nil, defaultExpiry(), false),
	}, nil
}

func (h *TokenHandler) listTokens(c *fiber.Ctx) error {
	data, err := h.settingsData(c)
	if err != nil {
		return err
	}
	return respond.Section(c, "tokens", data)
}

func (h *TokenHandler) createToken(c *fiber.Ctx) error {
	sub := readSubmission(c)
	req, errs := sub.request()
	var raw string
	if errs == nil {
		var err error
		raw, err = h.svc.CreateAPIToken(c.Context(), UserID(c), req)
		if err != nil && !errors.As(err, &errs) {
			return err
		}
	}
	data, err := h.settingsData(c)
	if err != nil {
		return err
	}
	if errs != nil {
		data["Name"] = sub.name
		data["Form"] = sub.form(errs)
		return respond.FormInvalid(c, "sections/tokens", data, respond.FieldErrors(errs))
	}
	data["NewToken"] = raw
	return respond.Section(c, "tokens", data)
}

func (h *TokenHandler) updateToken(c *fiber.Ctx) error {
	id := c.Params("id")
	sub := readSubmission(c)
	req, errs := sub.request()
	if errs == nil {
		err := h.svc.UpdateAPIToken(c.Context(), UserID(c), id, req)
		if errors.Is(err, ErrInvalidAPIToken) {
			return fiber.NewError(fiber.StatusNotFound, "token not found")
		}
		if err != nil && !errors.As(err, &errs) {
			return err
		}
	}
	data, err := h.settingsData(c)
	if err != nil {
		return err
	}
	if errs == nil {
		return respond.Section(c, "tokens", data)
	}
	views := data["Tokens"].([]tokenView)
	for i := range views {
		if views[i].ID == id {
			views[i].Form, views[i].Open = sub.form(errs), true
		}
	}
	return respond.FormInvalid(c, "sections/tokens", data, respond.FieldErrors(errs))
}

func (h *TokenHandler) revokeToken(c *fiber.Ctx) error {
	if err := h.svc.RevokeAPIToken(c.Context(), c.Params("id"), UserID(c)); err != nil {
		return err
	}
	data, err := h.settingsData(c)
	if err != nil {
		return err
	}
	return respond.Section(c, "tokens", data)
}
