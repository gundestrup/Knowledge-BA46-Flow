package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

func TestI18nEndpointNegotiatesLocale(t *testing.T) {
	_, _, srv := setup(t)
	get := func(query, accept string) (locale, label string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/i18n"+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Language", accept)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body struct {
			Locale   string         `json:"locale"`
			Locales  []string       `json:"locales"`
			Messages map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Vary") != "Accept-Language" ||
			!slices.Contains(body.Locales, "en") || !slices.Contains(body.Locales, "da") {
			t.Fatalf("status=%d vary=%q locales=%v", resp.StatusCode, resp.Header.Get("Vary"), body.Locales)
		}
		label, _ = body.Messages["ui.common.next"].(string)
		return body.Locale, label
	}

	_, english := get("", "en-US")
	_, danish := get("", "da-DK,da;q=0.9")
	if english == "" || danish == "" || english == danish {
		t.Fatalf("english=%q danish=%q", english, danish)
	}
	for _, tc := range []struct{ query, accept, locale, label string }{
		{"?lang=da", "en-US", "da", danish}, // the picker overrides the browser
		{"?lang=en", "da-DK", "en", english},
		{"", "fr-FR", "en", english}, // no catalog: fall back to English
	} {
		if locale, label := get(tc.query, tc.accept); locale != tc.locale || label != tc.label {
			t.Errorf("%q with %q = %q %q, want %q %q", tc.query, tc.accept, locale, label, tc.locale, tc.label)
		}
	}
}
